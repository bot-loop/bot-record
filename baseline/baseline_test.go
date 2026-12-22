package baseline

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"github.com/bot-loop/bot-record/sfjournal"
)

func ended(id int64, task, outcome, cause string) sfjournal.RunRow {
	return sfjournal.RunRow{ID: id, TaskID: task, Outcome: outcome, Cause: cause,
		StartedAt: id * 1000, EndedAt: sql.NullInt64{Int64: id*1000 + 1, Valid: true}}
}

func published(id int64, task, settled, head string) sfjournal.RunRow {
	r := ended(id, task, "published", "")
	r.Settled, r.MergedHead = settled, head
	r.URL = "https://github.com/o/r/pull/" + strconv.FormatInt(id, 10)
	return r
}

func TestRetryExhausted(t *testing.T) {
	runs := []sfjournal.RunRow{
		ended(1, "a", "failed", "verify_exhausted"),
		ended(2, "b", "interrupted", "verify_exhausted"),
		ended(3, "c", "failed", "agent_error"),
		ended(4, "d", "published", ""),
	}
	if got := FromJournal(runs).RetryExhausted; got != (Ratio{1, 3}) {
		t.Fatalf("1/3이어야 함: %v", got)
	}
}

func TestRetryExhaustedCauses(t *testing.T) {
	for _, c := range []string{"verify_exhausted", "review_exhausted", "repro_exhausted", "refresh_exhausted", "tests_missing"} {
		if got := FromJournal([]sfjournal.RunRow{ended(1, "a", "failed", c)}).RetryExhausted; got != (Ratio{1, 1}) {
			t.Errorf("%s가 소진으로 안 세짐: %v", c, got)
		}
	}
}

func TestRetryExhaustedSkipsOpenRuns(t *testing.T) {
	open := sfjournal.RunRow{ID: 1, TaskID: "a", Cause: "verify_exhausted"}
	if got := FromJournal([]sfjournal.RunRow{open}).RetryExhausted; got != (Ratio{0, 0}) {
		t.Fatalf("끝나지 않은 실행은 빠져야 함: %v", got)
	}
}

func TestMergedUnchanged(t *testing.T) {
	cases := []struct {
		name string
		runs []sfjournal.RunRow
		want Ratio
	}{
		{"마지막만 same", []sfjournal.RunRow{published(1, "a", "merged", "changed"), published(2, "a", "merged", "same")}, Ratio{1, 1}},
		{"마지막이 changed", []sfjournal.RunRow{published(1, "a", "merged", "same"), published(2, "a", "merged", "changed")}, Ratio{0, 1}},
		{"빈 값은 분모에서 빠짐", []sfjournal.RunRow{published(1, "a", "merged", "")}, Ratio{0, 0}},
		{"입력 순서와 무관", []sfjournal.RunRow{published(2, "a", "merged", "same"), published(1, "a", "merged", "changed")}, Ratio{1, 1}},
		{"일감 둘", []sfjournal.RunRow{published(1, "a", "merged", "same"), published(2, "b", "merged", "changed")}, Ratio{1, 2}},
		{"published가 아닌 실행은 안 봄", []sfjournal.RunRow{ended(1, "a", "failed", "")}, Ratio{0, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FromJournal(c.runs).MergedUnchanged; got != c.want {
				t.Fatalf("%v여야 함: %v", c.want, got)
			}
		})
	}
}

func TestRatioString(t *testing.T) {
	for r, want := range map[Ratio]string{
		{3, 12}: "3/12 (25.0%)",
		{0, 0}:  "0/0 (표본 없음)",
		{0, 4}:  "0/4 (0.0%)",
	} {
		if got := r.String(); got != want {
			t.Errorf("%v: %q가 아니라 %q", r, want, got)
		}
	}
}

func TestEmpty(t *testing.T) {
	m := FromJournal(nil)
	if m.RetryExhausted.Den != 0 || m.MergedUnchanged.Den != 0 || m.Runs != 0 || len(m.Tickets) != 0 {
		t.Fatalf("표본이 없어야 함: %+v", m)
	}
	if !strings.Contains(m.RetryExhausted.String(), "표본 없음") || !strings.Contains(m.MergedUnchanged.String(), "표본 없음") {
		t.Fatal("0%로 적히면 안 됨")
	}
}

func TestReruns(t *testing.T) {
	runs := []sfjournal.RunRow{ended(1, "a", "failed", ""), ended(2, "a", "failed", ""), published(3, "a", "merged", "same"), ended(4, "b", "published", "")}
	m := FromJournal(runs)
	if m.RerunsPerTask["a"] != 2 || m.RerunsPerTask["b"] != 0 {
		t.Fatalf("a=2, b=0이어야 함: %v", m.RerunsPerTask)
	}
	if len(m.Tickets) != 1 || m.Tickets[0].Reruns != 2 || m.Tickets[0].Repo != "o/r" || m.Tickets[0].PR != 3 {
		t.Fatalf("a만 일감이어야 함: %+v", m.Tickets)
	}
}

func TestTickets(t *testing.T) {
	closed := published(2, "b", "closed", "")
	waiting := published(3, "c", "", "")
	noURL := published(4, "d", "merged", "same")
	noURL.URL = ""
	m := FromJournal([]sfjournal.RunRow{published(1, "a", "merged", "same"), closed, waiting, noURL})
	var ids []string
	for _, tk := range m.Tickets {
		ids = append(ids, tk.TaskID)
	}
	if strings.Join(ids, ",") != "a,b,d" {
		t.Fatalf("병합·닫힘만 일감이어야 함: %v", ids)
	}
	if m.Tickets[0].PR != 1 || m.Tickets[0].Repo != "o/r" {
		t.Fatalf("PR 주소를 못 읽음: %+v", m.Tickets[0])
	}
	if m.Tickets[2].PR != 0 {
		t.Fatalf("주소 없으면 PR 0이어야 함: %+v", m.Tickets[2])
	}
}

func TestPeriod(t *testing.T) {
	m := FromJournal([]sfjournal.RunRow{{StartedAt: 2000}, {StartedAt: 1000}})
	if m.Runs != 2 || m.From.UnixMilli() != 1000 || m.To.UnixMilli() != 2000 {
		t.Fatalf("기간이 어긋남: %+v", m)
	}
}
