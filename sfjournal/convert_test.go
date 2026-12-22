package sfjournal

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bot-loop/bot-record/record"
)

func baseRun() RunRow {
	return RunRow{
		ID: 7, TaskID: "42", StartedAt: 1766400000000, EndedAt: sql.NullInt64{Int64: 1766400060000, Valid: true},
		Outcome: "published", CostMicros: 1500000, URL: "https://github.com/o/r/pull/143",
		PushedSHA: "aaa", MergeSHA: "bbb", FactoryVersion: "v0.3.0",
	}
}

func baseOpt() Options {
	return Options{Repository: "o/r", Trigger: "human"}
}

func one(t *testing.T, r RunRow, steps []StepRow, opt Options) (record.Run, Summary) {
	t.Helper()
	out, sum, err := Convert([]RunRow{r}, map[int64][]StepRow{r.ID: steps}, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("실행 1건이어야 함: %d", len(out))
	}
	return out[0], sum
}

func TestConvert_Status(t *testing.T) {
	cases := []struct{ outcome, cause, want string }{
		{"published", "", "success"},
		{"no_change", "no_change", "success"},
		{"skipped", "", "success"},
		{"waiting", "", "success"},
		{"failed", "timeout", "timeout"},
		{"failed", "agent_error", "failure"},
		{"interrupted", "", "failure"},
		{"blocked", "blocked", "undecidable"},
		{"escalated", "", "undecidable"},
	}
	for _, c := range cases {
		t.Run(c.outcome+"/"+c.cause, func(t *testing.T) {
			r := baseRun()
			r.Outcome, r.Cause = c.outcome, c.cause
			run, sum := one(t, r, nil, baseOpt())
			if got := run.Attrs[record.ExecutionStatus]; got != c.want {
				t.Fatalf("상태 %v, 기대 %s", got, c.want)
			}
			if len(sum.Invalid) != 0 {
				t.Fatalf("검사 실패: %v", sum.Invalid)
			}
		})
	}
	t.Run("모르는 outcome", func(t *testing.T) {
		r := baseRun()
		r.Outcome = "merged_weird"
		_, _, err := Convert([]RunRow{r}, nil, baseOpt())
		if err == nil || !strings.Contains(err.Error(), "merged_weird") {
			t.Fatalf("오류가 필요함: %v", err)
		}
	})
	t.Run("끝나지 않은 실행", func(t *testing.T) {
		r := baseRun()
		r.EndedAt = sql.NullInt64{}
		r.Outcome = ""
		out, sum, err := Convert([]RunRow{r}, nil, baseOpt())
		if err != nil || len(out) != 0 || sum.SkippedOpen != 1 || sum.Runs != 1 || sum.Converted != 0 {
			t.Fatalf("out=%d sum=%+v err=%v", len(out), sum, err)
		}
	})
}

func TestConvert_Fields(t *testing.T) {
	steps := []StepRow{
		{RunID: 7, Attempt: 1, Name: "agent", OK: true, StartedAt: 1766400001000, EndedAt: 1766400030000, CostMicros: 1000000, Model: "claude-x", PromptSHA: "p1"},
		{RunID: 7, Attempt: 1, Name: "verify", OK: false, StartedAt: 1766400030000, EndedAt: 1766400040000},
		{RunID: 7, Attempt: 2, Name: "review2", OK: true, StartedAt: 1766400040000, EndedAt: 1766400050000, Model: "gpt-y"},
	}
	run, sum := one(t, baseRun(), steps, baseOpt())
	want := record.Span{
		record.BotID: "software-factory", record.BotVersion: "v0.3.0", record.TaskKey: "42",
		record.LatencyMs: int64(60000), record.CostUSD: 1.5, record.PRNumber: int64(143),
		record.OutputRef: "https://github.com/o/r/pull/143", record.ReviewSHA: "aaa", record.MergeSHA: "bbb",
		record.Repository: "o/r", record.DataScope: "internal", record.Trigger: "human", record.ExecutionStatus: "success",
	}
	for k, v := range want {
		if run.Attrs[k] != v {
			t.Errorf("%s = %#v, 기대 %#v", k, run.Attrs[k], v)
		}
	}
	if len(run.Attrs) != len(want) {
		t.Errorf("속성 수 %d, 기대 %d: %v", len(run.Attrs), len(want), run.Attrs)
	}
	if !run.Start.Equal(time.UnixMilli(1766400000000)) || run.Start.Location() != time.UTC || run.End.Location() != time.UTC {
		t.Errorf("시각이 UTC 밀리초 변환이 아님: %v %v", run.Start, run.End)
	}
	if len(run.Steps) != 3 {
		t.Fatalf("단계 %d건", len(run.Steps))
	}
	s0, s1, s2 := run.Steps[0], run.Steps[1], run.Steps[2]
	if s0.Kind() != record.StepModel || s0.Attrs[record.ProviderName] != "anthropic" || s0.Attrs[record.CostUSD] != 1.0 ||
		s0.Attrs[record.PromptVersion] != "p1" || s0.Attrs[record.RequestModel] != "claude-x" ||
		s0.Attrs["bot.attempt"] != int64(1) || s0.Attrs[record.ExecutionStatus] != "success" {
		t.Errorf("단계 0: %v", s0.Attrs)
	}
	if _, ok := s1.Attrs[record.RequestModel]; ok || s1.Kind() != record.StepOther || s1.Attrs[record.ExecutionStatus] != "failure" {
		t.Errorf("단계 1: %v", s1.Attrs)
	}
	if _, ok := s1.Attrs[record.CostUSD]; ok {
		t.Errorf("비용 0인 단계에 bot.cost_usd가 있음")
	}
	if s2.Attrs[record.ProviderName] != "openai" || s2.Attrs["bot.attempt"] != int64(2) {
		t.Errorf("단계 2: %v", s2.Attrs)
	}
	if len(sum.Invalid) != 0 {
		t.Errorf("검사 실패: %v", sum.Invalid)
	}
	if err := run.Validate(nil); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestProvider(t *testing.T) {
	for model, want := range map[string]string{
		"claude-opus": "anthropic", "gpt-5": "openai", "o1-mini": "openai", "o3": "openai",
		"o4-mini": "openai", "codex-x": "openai", "mistery-1": "unknown",
	} {
		if got := provider(model); got != want {
			t.Errorf("provider(%q) = %q, 기대 %q", model, got, want)
		}
	}
}

func TestConvert_Edges(t *testing.T) {
	step := StepRow{RunID: 7, Attempt: 1, Name: "agent", OK: true, StartedAt: 1766400001000, EndedAt: 1766400002000, Model: "claude-x"}
	t.Run("판 비어 있음", func(t *testing.T) {
		r := baseRun()
		r.FactoryVersion = ""
		run, sum := one(t, r, nil, baseOpt())
		if run.Attrs[record.BotVersion] != "unknown" || sum.MissingVersion != 1 {
			t.Fatalf("%v %+v", run.Attrs[record.BotVersion], sum)
		}
	})
	t.Run("PR 아닌 URL", func(t *testing.T) {
		r := baseRun()
		r.URL = "https://example.com/x"
		run, _ := one(t, r, nil, baseOpt())
		if _, ok := run.Attrs[record.PRNumber]; ok || run.Attrs[record.OutputRef] != r.URL {
			t.Fatalf("%v", run.Attrs)
		}
	})
	t.Run("URL 없음", func(t *testing.T) {
		r := baseRun()
		r.URL = ""
		run, _ := one(t, r, nil, baseOpt())
		_, a := run.Attrs[record.PRNumber]
		_, b := run.Attrs[record.OutputRef]
		if a || b {
			t.Fatalf("%v", run.Attrs)
		}
	})
	t.Run("sha 없음", func(t *testing.T) {
		r := baseRun()
		r.PushedSHA, r.MergeSHA = "", ""
		run, _ := one(t, r, nil, baseOpt())
		_, a := run.Attrs[record.ReviewSHA]
		_, b := run.Attrs[record.MergeSHA]
		if a || b {
			t.Fatalf("%v", run.Attrs)
		}
	})
	t.Run("모르는 모델", func(t *testing.T) {
		s := step
		s.Model = "mistery-1"
		run, sum := one(t, baseRun(), []StepRow{s}, baseOpt())
		if run.Steps[0].Attrs[record.ProviderName] != "unknown" || sum.UnknownProvider != 1 {
			t.Fatalf("%v %+v", run.Steps[0].Attrs, sum)
		}
	})
	t.Run("단계가 실행 밖", func(t *testing.T) {
		s := step
		s.StartedAt = 1766399999000
		run, sum := one(t, baseRun(), []StepRow{s}, baseOpt())
		if len(sum.Invalid) != 1 || !strings.HasPrefix(sum.Invalid[0], "run 7: ") || strings.Contains(sum.Invalid[0], "\n") || len(run.Steps) != 1 {
			t.Fatalf("%q", sum.Invalid)
		}
		if sum.Converted != 1 {
			t.Fatalf("검사 실패 실행도 바꾼 수에 들어야 함: %+v", sum)
		}
	})
	t.Run("BotID 지정", func(t *testing.T) {
		opt := baseOpt()
		opt.BotID = "x"
		run, _ := one(t, baseRun(), nil, opt)
		if run.Attrs[record.BotID] != "x" {
			t.Fatal(run.Attrs[record.BotID])
		}
	})
	for name, opt := range map[string]Options{
		"저장소 형식":    {Repository: "r", Trigger: "human"},
		"저장소 비어 있음": {Trigger: "human"},
		"트리거 열거 밖":  {Repository: "o/r", Trigger: "cron"},
		"트리거 빈 값":   {Repository: "o/r"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := Convert([]RunRow{baseRun()}, nil, opt); err == nil {
				t.Fatal("오류가 필요함")
			}
		})
	}
}
