package record

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

func validRun() Run {
	return Run{
		Attrs: valid(),
		Start: t0,
		End:   t0.Add(10 * time.Second),
		Steps: []Step{
			{Name: "read file", Start: t0.Add(1 * time.Second), End: t0.Add(2 * time.Second),
				Attrs: Span{ToolName: "read_file", ToolReadonly: true, ToolResultStatus: "ok"}},
			{Name: "review", Start: t0.Add(3 * time.Second), End: t0.Add(8 * time.Second),
				Attrs: Span{ProviderName: "anthropic", RequestModel: "m", InputTokens: int64(10)}},
		},
	}
}

func TestRunValidate(t *testing.T) {
	ext := []string{"anthropic", "openai"}
	cases := []struct {
		name    string
		mutate  func(*Run)
		wantErr string // 비어 있으면 통과해야 함
	}{
		{"정상", func(r *Run) {}, ""},
		{"루트 필수 누락", func(r *Run) { delete(r.Attrs, BotID) }, "bot.id"},
		{"시작 없음", func(r *Run) { r.Start = time.Time{} }, "실행 시작 시각 없음"},
		{"끝 없음", func(r *Run) { r.End = time.Time{} }, "실행 끝 시각 없음"},
		{"끝이 시작보다 이름", func(r *Run) { r.End = t0.Add(-time.Second) }, "실행 끝이 시작보다 이름"},
		{"시작=끝", func(r *Run) { r.End = r.Start; r.Steps = nil }, ""},
		{"단계 이름 없음", func(r *Run) { r.Steps[0].Name = "" }, "단계 0"},
		{"단계가 실행보다 먼저", func(r *Run) { r.Steps[0].Start = t0.Add(-time.Second) }, "단계 시각이 실행 시각 밖"},
		{"단계가 실행보다 늦게 끝남", func(r *Run) { r.Steps[1].End = t0.Add(11 * time.Second) }, "단계 시각이 실행 시각 밖"},
		{"단계가 실행 경계와 같음", func(r *Run) { r.Steps[0].Start = r.Start; r.Steps[1].End = r.End }, ""},
		{"단계 끝<시작", func(r *Run) { r.Steps[0].End = t0 }, "단계 끝이 시작보다 이름"},
		{"도구 readonly 누락", func(r *Run) { delete(r.Steps[0].Attrs, ToolReadonly) }, "bot.tool.readonly"},
		{"도구 결과 누락", func(r *Run) { delete(r.Steps[0].Attrs, ToolResultStatus) }, "bot.tool.result_status"},
		{"모델 제공자 누락", func(r *Run) { delete(r.Steps[1].Attrs, ProviderName) }, "gen_ai.provider.name"},
		{"모델 제공자 빈 문자열", func(r *Run) { r.Steps[1].Attrs[ProviderName] = "" }, "gen_ai.provider.name"},
		{"단계 원문 키", func(r *Run) { r.Steps[1].Attrs["gen_ai.output.messages"] = "x" }, "gen_ai.output.messages"},
		{"단계 값 타입", func(r *Run) { r.Steps[1].Attrs[InputTokens] = "10" }, "gen_ai.usage.input_tokens"},
		{"고객 데이터 외부 단계", func(r *Run) {
			r.Attrs[DataScope] = "customer"
			r.Attrs[ProviderName] = "internal"
		}, "단계 1"},
		{"고객 데이터 사내 단계", func(r *Run) {
			r.Attrs[DataScope] = "customer"
			r.Attrs[ProviderName] = "internal"
			r.Steps[1].Attrs[ProviderName] = "internal"
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := validRun()
			c.mutate(&r)
			err := r.Validate(ext)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("통과해야 하는데 거부됨: %v", err)
			case c.wantErr != "" && err == nil:
				t.Fatal("거부해야 하는데 통과됨")
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("오류 문구에 %q 없음: %v", c.wantErr, err)
			}
		})
	}
}

func TestStepKind(t *testing.T) {
	cases := []struct {
		name  string
		attrs Span
		want  StepKind
	}{
		{"도구 키만", Span{ToolName: "x"}, StepTool},
		{"모델 키만", Span{RequestModel: "m"}, StepModel},
		{"둘 다", Span{ToolName: "x", RequestModel: "m"}, StepTool},
		{"없음", Span{}, StepOther},
	}
	for _, c := range cases {
		if got := (Step{Attrs: c.attrs}).Kind(); got != c.want {
			t.Errorf("%s: 종류 %d, 기대 %d", c.name, got, c.want)
		}
	}
}

func TestDecodeRun(t *testing.T) {
	const times = `"start":"2026-12-22T00:00:00Z","end":"2026-12-22T00:00:01Z"`
	good := `{"attrs":{"gen_ai.usage.input_tokens":12,"bot.cost_usd":0.25},` + times +
		`,"steps":[{"name":"s","start":"2026-12-22T00:00:00Z","end":"2026-12-22T00:00:01Z","attrs":{"bot.latency_ms":5}}]}`

	r, err := DecodeRun(strings.NewReader(good))
	if err != nil {
		t.Fatalf("정상 입력 거부: %v", err)
	}
	if v, ok := r.Attrs[InputTokens].(int64); !ok || v != 12 {
		t.Errorf("정수가 int64로 안 바뀜: %#v", r.Attrs[InputTokens])
	}
	if v, ok := r.Attrs[CostUSD].(float64); !ok || v != 0.25 {
		t.Errorf("실수가 float64로 안 바뀜: %#v", r.Attrs[CostUSD])
	}
	if v, ok := r.Steps[0].Attrs[LatencyMs].(int64); !ok || v != 5 {
		t.Errorf("단계 정수가 int64로 안 바뀜: %#v", r.Steps[0].Attrs[LatencyMs])
	}
	if !r.Start.Equal(t0) || len(r.Steps) != 1 {
		t.Errorf("시각이나 단계가 틀림: %+v", r)
	}

	bad := []struct{ name, in string }{
		{"모르는 필드", `{"attrs":{},"extra":1,` + times + `}`},
		{"두 건", good + good},
		{"뒤에 닫는 중괄호", good + `}`},
		{"뒤에 닫는 대괄호", good + `]`},
		{"깨진 JSON", `{`},
		{"숫자 범위 초과", `{"attrs":{"bot.cost_usd":1e999},` + times + `}`},
	}
	for _, c := range bad {
		if _, err := DecodeRun(strings.NewReader(c.in)); err == nil {
			t.Errorf("%s: 오류가 나야 하는데 통과함", c.name)
		}
	}
}
