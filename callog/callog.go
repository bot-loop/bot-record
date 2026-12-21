// Package callog는 봇이 실행 한 번마다 남기는 호출 기록이다. 하루 한 파일(UTC 날짜)에
// 한 줄씩 붙이고, 일일 대사(reconcile)가 그날 파일을 읽어 봇별 호출 수를 센다.
package callog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ErrNoLog는 그날 호출 기록 파일이 없다는 뜻이다. 조용한 날과 수집기가 꺼진 날을 가를 수 없어 수집 실패로 본다.
var ErrNoLog = errors.New("그날 호출 기록 파일 없음")

var traceIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Entry는 봇이 실행 한 번마다 남기는 호출 기록 한 줄이다.
type Entry struct {
	BotID   string    `json:"bot_id"`
	TraceID string    `json:"trace_id"` // 32자리 소문자 16진수(W3C trace-id)
	At      time.Time `json:"at"`
}

func (e Entry) validate() error {
	if e.BotID == "" {
		return errors.New("bot_id가 비어 있음")
	}
	if !traceIDPattern.MatchString(e.TraceID) || strings.Trim(e.TraceID, "0") == "" {
		return fmt.Errorf("trace_id %q는 0이 아닌 32자리 소문자 16진수여야 함", e.TraceID)
	}
	if e.At.IsZero() {
		return errors.New("at이 0 값")
	}
	return nil
}

func fileName(day string) string { return day + ".jsonl" }

// Append는 dir/<At의 UTC 날짜>.jsonl 끝에 e를 한 줄로 붙인다. 폴더가 없으면 만든다.
func Append(dir string, e Entry) error {
	if err := e.validate(); err != nil {
		return fmt.Errorf("호출 기록: %w", err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("호출 기록 직렬화: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("호출 기록 폴더: %w", err)
	}
	path := filepath.Join(dir, fileName(e.At.UTC().Format(time.DateOnly)))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("호출 기록 열기: %w", err)
	}
	_, werr := f.Write(append(line, '\n'))
	if err := errors.Join(werr, f.Close()); err != nil {
		return fmt.Errorf("호출 기록 쓰기: %w", err)
	}
	return nil
}

// Count는 dir/<day>.jsonl을 읽어 봇별 서로 다른 trace_id 수를 돌려준다. 재시도는 같은 trace에 붙으므로
// 줄 수가 아닌 trace 수로 센다. 형식이 틀린 줄이나 다른 날 줄이 하나라도 있으면 건너뛰지 않고 오류를 낸다.
func Count(dir, day string) (map[string]int, error) {
	path := filepath.Join(dir, fileName(day))
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNoLog, path)
	}
	if err != nil {
		return nil, fmt.Errorf("호출 기록 열기: %w", err)
	}

	traces := map[string]map[string]struct{}{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; sc.Scan(); n++ {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			return nil, fmt.Errorf("%s %d번째 줄: %w", path, n, err)
		}
		if err := e.validate(); err != nil {
			return nil, fmt.Errorf("%s %d번째 줄: %w", path, n, err)
		}
		if got := e.At.UTC().Format(time.DateOnly); got != day {
			return nil, fmt.Errorf("%s %d번째 줄: 날짜 %s가 파일 날짜 %s와 다름", path, n, got, day)
		}
		if traces[e.BotID] == nil {
			traces[e.BotID] = map[string]struct{}{}
		}
		traces[e.BotID][e.TraceID] = struct{}{}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s 읽기: %w", path, err)
	}
	counts := make(map[string]int, len(traces))
	for bot, set := range traces {
		counts[bot] = len(set)
	}
	return counts, nil
}
