package reconcile

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeCounts struct {
	m   map[string]int
	err error
}

func (f fakeCounts) CountCalls(context.Context, Day) (map[string]int, error) { return f.m, f.err }
func (f fakeCounts) CountTraces(context.Context, Day) (map[string]int, error) {
	return f.m, f.err
}

func TestCollect(t *testing.T) {
	boom := errors.New("boom")
	day, err := ParseDay("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	expect := []Expectation{{Bot: "review", MinRuns: 0}}
	tests := []struct {
		name      string
		calls     fakeCounts
		traces    fakeCounts
		wantOK    bool
		wantKinds []Kind
		wantErrs  []string
	}{
		{"정상", fakeCounts{m: map[string]int{"review": 5}}, fakeCounts{m: map[string]int{"review": 5}}, true, nil, nil},
		{"한 건 빠짐", fakeCounts{m: map[string]int{"review": 5}}, fakeCounts{m: map[string]int{"review": 4}}, false, []Kind{Mismatch}, nil},
		{"호출 수집 실패", fakeCounts{err: boom}, fakeCounts{m: map[string]int{"review": 5}}, false, []Kind{Silent}, []string{"호출 수 수집: boom"}},
		{"trace 수집 실패", fakeCounts{m: map[string]int{"review": 5}}, fakeCounts{err: boom}, false, []Kind{Silent}, []string{"trace 수 수집: boom"}},
		{"호출 수가 성공했지만 nil", fakeCounts{}, fakeCounts{m: map[string]int{}}, true, nil, nil},
		{"trace 수가 성공했지만 nil", fakeCounts{m: map[string]int{}}, fakeCounts{}, true, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rep, errs := Collect(context.Background(), day, expect, tt.calls, tt.traces)
			if rep.OK() != tt.wantOK {
				t.Fatalf("OK = %v, problems %+v", rep.OK(), rep.Problems)
			}
			if len(rep.Problems) != len(tt.wantKinds) {
				t.Fatalf("problems %+v, want kinds %v", rep.Problems, tt.wantKinds)
			}
			for i, k := range tt.wantKinds {
				if rep.Problems[i].Kind != k {
					t.Errorf("problems[%d].Kind = %s, want %s", i, rep.Problems[i].Kind, k)
				}
			}
			if len(errs) != len(tt.wantErrs) {
				t.Fatalf("errs %v, want %v", errs, tt.wantErrs)
			}
			for i, w := range tt.wantErrs {
				if errs[i].Error() != w {
					t.Errorf("errs[%d] = %q, want %q", i, errs[i], w)
				}
			}
			if rep.Day != "2026-12-22" {
				t.Errorf("Day = %q", rep.Day)
			}
		})
	}
}

func TestParseDay(t *testing.T) {
	d, err := ParseDay("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	wantStart := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	if !d.Start.Equal(wantStart) || !d.End.Equal(wantStart.AddDate(0, 0, 1)) || d.Label != "2026-12-22" {
		t.Fatalf("got %+v", d)
	}
	for _, s := range []string{"2026-13-01", "20261222", ""} {
		if _, err := ParseDay(s); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
			t.Errorf("ParseDay(%q) err = %v", s, err)
		}
	}
}
