package reconcile

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/bot-loop/bot-record/callog"
)

// CallLog는 callog 파일을 CallCounter로 쓴다.
type CallLog struct{ Dir string }

// CountCalls는 그날 호출 기록 파일에서 봇별 서로 다른 trace 수를 센다.
func (c CallLog) CountCalls(_ context.Context, d Day) (map[string]int, error) {
	return callog.Count(c.Dir, d.Label)
}

// FileTraces는 {"day":"2026-12-22","traces":{"review-bot":5}} 모양의 JSON에서 trace 수를 읽는다.
// Langfuse를 쓰기 전과 테스트에서 쓴다.
type FileTraces struct{ Path string }

// CountTraces는 파일의 trace 수를 돌려준다. 날짜가 다르거나 모르는 필드, 음수 값은 오류다.
func (f FileTraces) CountTraces(_ context.Context, d Day) (map[string]int, error) {
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, fmt.Errorf("trace 수 파일 읽기: %w", err)
	}
	var in struct {
		Day    string         `json:"day"`
		Traces map[string]int `json:"traces"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, fmt.Errorf("trace 수 파일 %s: %w", f.Path, err)
	}
	if in.Day != d.Label {
		return nil, fmt.Errorf("trace 수 파일 %s의 날짜 %q가 %q와 다름", f.Path, in.Day, d.Label)
	}
	for bot, n := range in.Traces {
		if n < 0 {
			return nil, fmt.Errorf("trace 수 파일 %s: %s의 값 %d가 음수", f.Path, bot, n)
		}
	}
	return in.Traces, nil
}
