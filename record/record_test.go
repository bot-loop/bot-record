package record

import (
	"strings"
	"testing"
)

func valid() Span {
	return Span{
		BotID:           "review-bot",
		BotVersion:      "0.1.0",
		Trigger:         "human",
		TaskKey:         "PROJ-1",
		ExecutionStatus: "success",
		DataScope:       "internal",
	}
}

func TestValidate_OK(t *testing.T) {
	if err := valid().Validate(nil); err != nil {
		t.Fatalf("정상 기록이 거부됨: %v", err)
	}
}

func TestValidate_MissingRequired(t *testing.T) {
	s := valid()
	delete(s, TaskKey)
	err := s.Validate(nil)
	if err == nil || !strings.Contains(err.Error(), TaskKey) {
		t.Fatalf("task_key 누락을 못 잡음: %v", err)
	}
}

func TestValidate_EnumOutOfRange(t *testing.T) {
	s := valid()
	s[ExecutionStatus] = "ok"
	if err := s.Validate(nil); err == nil {
		t.Fatal("허용 밖 실행 상태를 통과시킴")
	}
}

func TestValidate_CustomerDataToExternalModel(t *testing.T) {
	s := valid()
	s[DataScope] = "customer"
	s[ProviderName] = "anthropic"
	if err := s.Validate([]string{"anthropic", "openai"}); err == nil {
		t.Fatal("고객 데이터를 외부 모델로 보낸 기록을 통과시킴")
	}
	s[ProviderName] = "internal"
	if err := s.Validate([]string{"anthropic", "openai"}); err != nil {
		t.Fatalf("사내 모델 기록이 거부됨: %v", err)
	}
}

func TestParseAction(t *testing.T) {
	if _, err := ParseAction(`{"action":"block_ip","target":"203.0.113.10","reason":"rate"}`); err != nil {
		t.Fatalf("정상 제안 거부: %v", err)
	}
	for _, bad := range []string{
		`{"action":"block_ip","target":"203.0.113.10"}`,
		`{"action":"block_ip","target":"x","reason":"y","execute":true}`,
		`not json`,
	} {
		if _, err := ParseAction(bad); err == nil {
			t.Errorf("잘못된 제안을 통과시킴: %s", bad)
		}
	}
}

func TestFindingLabel(t *testing.T) {
	if !SeverityOverrated.Valid() || FindingLabel("maybe").Valid() {
		t.Fatal("판정 라벨 검사가 틀림")
	}
}

func TestValidate_Rules(t *testing.T) {
	ext := []string{"anthropic", "openai"}
	cases := []struct {
		name    string
		mutate  func(Span)
		wantErr string // 비어 있으면 통과해야 함
	}{
		{"접두사 밖 키", func(s Span) { s["user.email"] = "a@b" }, "user.email"},
		{"원문 키", func(s Span) { s["gen_ai.input.messages"] = "hi" }, "gen_ai.input.messages"},
		{"원문 키(구형)", func(s Span) { s["gen_ai.prompt"] = "hi" }, "gen_ai.prompt"},
		{"정수 자리에 문자열", func(s Span) { s[InputTokens] = "12" }, "gen_ai.usage.input_tokens"},
		{"음수 토큰", func(s Span) { s[OutputTokens] = -1 }, "gen_ai.usage.output_tokens"},
		{"정수 int64 허용", func(s Span) { s[InputTokens] = int64(12) }, ""},
		{"비용 int 허용", func(s Span) { s[CostUSD] = 0 }, ""},
		{"비용 음수", func(s Span) { s[CostUSD] = -0.1 }, "bot.cost_usd"},
		{"확신 1 초과", func(s Span) { s[Confidence] = 1.5 }, "bot.confidence"},
		{"확신 경계 1", func(s Span) { s[Confidence] = 1.0 }, ""},
		{"readonly 문자열", func(s Span) { s[ToolReadonly] = "true" }, "bot.tool.readonly"},
		{"도구 결과 열거 밖", func(s Span) { s[ToolResultStatus] = "fine" }, "bot.tool.result_status"},
		{"만료 시각 형식", func(s Span) { s[ApprovalExpiresAt] = "tomorrow" }, "bot.approval_expires_at"},
		{"만료 시각 정상", func(s Span) { s[ApprovalExpiresAt] = "2026-12-23T09:00:00Z" }, ""},
		{"맵 값", func(s Span) { s[Category] = map[string]any{} }, "bot.category"},
		{"nil 값", func(s Span) { s[Category] = nil }, "bot.category"},
		{"알려지지 않은 bot 키 문자열", func(s Span) { s["bot.extra"] = "x" }, ""},
		{"알려지지 않은 bot 키 맵", func(s Span) { s["bot.extra"] = []string{"x"} }, "bot.extra"},
		{"문자열 키에 숫자", func(s Span) { s[BotID] = 7 }, "bot.id"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := valid()
			c.mutate(s)
			err := s.Validate(ext)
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

func TestValidate_ErrorOrderStable(t *testing.T) {
	s := valid()
	s["user.email"] = "a@b"
	s["gen_ai.prompt"] = "hi"
	s[InputTokens] = "12"
	s[CostUSD] = -1.0
	first := s.Validate(nil).Error()
	for i := 0; i < 100; i++ {
		if got := s.Validate(nil).Error(); got != first {
			t.Fatalf("오류 순서가 바뀜:\n%s\n%s", first, got)
		}
	}
}
