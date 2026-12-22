package sfjournal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bot-loop/bot-record/record"
)

// Options는 변환 옵션이다.
type Options struct {
	BotID      string // 기본 "software-factory"
	Repository string // 필수, "owner/name"
	Trigger    string // 필수, record 열거값. 저널에 기록이 없어 사람이 정해 넘김
}

// Summary는 변환 결과 수다.
type Summary struct {
	Runs            int      // 읽은 실행 수
	Converted       int      // 바꾼 실행 수
	SkippedOpen     int      // 끝나지 않은 실행(ended_at NULL)
	MissingVersion  int      // factory_version이 비어 "unknown"으로 채운 수
	UnknownProvider int      // 모델 이름으로 제공자를 못 정한 단계 수
	Invalid         []string // "run 12: <Validate 오류>" 형식
}

var (
	repoPattern = regexp.MustCompile(`^[^/\s]+/[^/\s]+$`)
	prPattern   = regexp.MustCompile(`/pull/(\d+)$`)
	triggers    = []string{"human", "schedule", "interject", "bot"}
)

// Convert는 실행과 단계를 record.Run으로 바꾸고 하나씩 Validate한다.
// 검사에 실패한 실행도 결과 목록에서 빼지 않고 Summary.Invalid에 이유를 남긴다.
func Convert(runs []RunRow, steps map[int64][]StepRow, opt Options) ([]record.Run, Summary, error) {
	if opt.BotID == "" {
		opt.BotID = "software-factory"
	}
	if !repoPattern.MatchString(opt.Repository) {
		return nil, Summary{}, fmt.Errorf("옵션 Repository는 owner/name 형식이어야 함: %q", opt.Repository)
	}
	if !contains(triggers, opt.Trigger) {
		return nil, Summary{}, fmt.Errorf("옵션 Trigger는 %s 중 하나여야 함: %q", strings.Join(triggers, "|"), opt.Trigger)
	}
	sum := Summary{Runs: len(runs)}
	var out []record.Run
	for _, r := range runs {
		if !r.EndedAt.Valid {
			sum.SkippedOpen++
			continue
		}
		status, err := executionStatus(r)
		if err != nil {
			return nil, Summary{}, err
		}
		run := record.Run{
			Attrs: record.Span{
				record.BotID:           opt.BotID,
				record.BotVersion:      r.FactoryVersion,
				record.Trigger:         opt.Trigger,
				record.TaskKey:         r.TaskID,
				record.ExecutionStatus: status,
				record.DataScope:       "internal",
				record.Repository:      opt.Repository,
				record.LatencyMs:       r.EndedAt.Int64 - r.StartedAt,
				record.CostUSD:         float64(r.CostMicros) / 1e6,
			},
			Start: time.UnixMilli(r.StartedAt).UTC(),
			End:   time.UnixMilli(r.EndedAt.Int64).UTC(),
		}
		if r.FactoryVersion == "" {
			run.Attrs[record.BotVersion] = "unknown"
			sum.MissingVersion++
		}
		if r.URL != "" {
			run.Attrs[record.OutputRef] = r.URL
			if m := prPattern.FindStringSubmatch(r.URL); m != nil {
				if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
					run.Attrs[record.PRNumber] = n
				}
			}
		}
		setIfNotEmpty(run.Attrs, record.ReviewSHA, r.PushedSHA)
		setIfNotEmpty(run.Attrs, record.MergeSHA, r.MergeSHA)
		for _, s := range steps[r.ID] {
			step, unknownProvider := convertStep(s)
			if unknownProvider {
				sum.UnknownProvider++
			}
			run.Steps = append(run.Steps, step)
		}
		if err := run.Validate(nil); err != nil {
			sum.Invalid = append(sum.Invalid, fmt.Sprintf("run %d: %s", r.ID, oneLine(err.Error())))
		}
		out = append(out, run)
		sum.Converted++
	}
	return out, sum, nil
}

func executionStatus(r RunRow) (string, error) {
	switch r.Outcome {
	case "published", "no_change", "skipped", "waiting":
		return "success", nil
	case "failed":
		if r.Cause == "timeout" {
			return "timeout", nil
		}
		return "failure", nil
	case "interrupted":
		return "failure", nil
	case "blocked", "escalated":
		return "undecidable", nil
	}
	return "", fmt.Errorf("run %d: 모르는 outcome %q", r.ID, r.Outcome)
}

func convertStep(s StepRow) (step record.Step, unknownProvider bool) {
	status := "failure"
	if s.OK {
		status = "success"
	}
	step = record.Step{
		Name:  s.Name,
		Start: time.UnixMilli(s.StartedAt).UTC(),
		End:   time.UnixMilli(s.EndedAt).UTC(),
		Attrs: record.Span{
			record.ExecutionStatus: status,
			"bot.attempt":          s.Attempt,
		},
	}
	if s.Model != "" {
		step.Attrs[record.RequestModel] = s.Model
		p := provider(s.Model)
		step.Attrs[record.ProviderName] = p
		unknownProvider = p == "unknown"
	}
	if s.CostMicros > 0 {
		step.Attrs[record.CostUSD] = float64(s.CostMicros) / 1e6
	}
	setIfNotEmpty(step.Attrs, record.PromptVersion, s.PromptSHA)
	return step, unknownProvider
}

func provider(model string) string {
	switch {
	case strings.HasPrefix(model, "claude"):
		return "anthropic"
	case hasAnyPrefix(model, "gpt", "o1", "o3", "o4", "codex"):
		return "openai"
	}
	return "unknown"
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func setIfNotEmpty(s record.Span, key, v string) {
	if v != "" {
		s[key] = v
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", "; ")), " ")
}
