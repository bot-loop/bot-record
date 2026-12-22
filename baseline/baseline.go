// Package baseline은 봇을 붙이기 전 기준선 지표를 software-factory 저널과 GitHub 활동에서 계산한다.
// 계산은 모두 규칙 코드이고 모델을 쓰지 않는다.
package baseline

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/bot-loop/bot-record/sfjournal"
)

// Ratio는 비율 지표의 분자와 분모다.
type Ratio struct {
	Num, Den int
}

// String은 "3/12 (25.0%)"를 돌려준다. 분모가 0이면 0%가 아니라 "0/0 (표본 없음)"이다.
func (r Ratio) String() string {
	if r.Den == 0 {
		return fmt.Sprintf("%d/0 (표본 없음)", r.Num)
	}
	return fmt.Sprintf("%d/%d (%.1f%%)", r.Num, r.Den, 100*float64(r.Num)/float64(r.Den))
}

// Add는 두 비율의 분자끼리, 분모끼리 더한다.
func (r Ratio) Add(o Ratio) Ratio { return Ratio{r.Num + o.Num, r.Den + o.Den} }

// Ticket은 검토 요청의 결말(병합 또는 닫힘)이 난 일감이다.
type Ticket struct {
	TaskID  string
	Repo    string // owner/name, 검토 요청 주소에서 읽음
	PR      int    // 0이면 주소에서 PR 번호를 못 읽음
	Reruns  int    // 같은 일감의 (실행 수 - 1)
	Settled string // merged 또는 closed
}

// JournalMetrics는 저널만으로 계산되는 지표다.
type JournalMetrics struct {
	Runs            int
	From, To        time.Time // 실행 시작 시각의 처음과 끝(UTC). 실행이 없으면 영값
	RetryExhausted  Ratio
	MergedUnchanged Ratio
	RerunsPerTask   map[string]int
	Tickets         []Ticket // 일감 ID 순
}

var exhaustedCauses = map[string]bool{
	"verify_exhausted":  true,
	"review_exhausted":  true,
	"repro_exhausted":   true,
	"refresh_exhausted": true,
	"tests_missing":     true,
}

var prURL = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/pull/(\d+)$`)

// FromJournal은 runs(id 순 또는 아무 순서)에서 저널 지표를 계산한다.
//
//   - 재시도 소진율: 끝난 실행 중 interrupted를 뺀 것 대비 cause가 소진 계열인 실행
//   - 무수정 머지율: 일감별 마지막 published 실행 중 merged_head가 same 또는 changed인 것 대비 same
//   - 일감 목록: 마지막 published 실행의 settled가 merged 또는 closed인 일감
func FromJournal(runs []sfjournal.RunRow) JournalMetrics {
	m := JournalMetrics{RerunsPerTask: map[string]int{}}
	count := map[string]int{}
	lastPub := map[string]sfjournal.RunRow{}
	for _, r := range runs {
		m.Runs++
		at := time.UnixMilli(r.StartedAt).UTC()
		if m.From.IsZero() || at.Before(m.From) {
			m.From = at
		}
		if at.After(m.To) {
			m.To = at
		}
		count[r.TaskID]++
		if r.EndedAt.Valid && r.Outcome != "interrupted" {
			m.RetryExhausted.Den++
			if exhaustedCauses[r.Cause] {
				m.RetryExhausted.Num++
			}
		}
		if r.Outcome == "published" {
			if p, ok := lastPub[r.TaskID]; !ok || r.ID > p.ID {
				lastPub[r.TaskID] = r
			}
		}
	}
	for id, n := range count {
		m.RerunsPerTask[id] = n - 1
	}
	for id, r := range lastPub {
		switch r.MergedHead {
		case "same":
			m.MergedUnchanged.Num++
			m.MergedUnchanged.Den++
		case "changed":
			m.MergedUnchanged.Den++
		}
		if r.Settled != "merged" && r.Settled != "closed" {
			continue
		}
		t := Ticket{TaskID: id, Reruns: m.RerunsPerTask[id], Settled: r.Settled}
		if g := prURL.FindStringSubmatch(r.URL); g != nil {
			t.Repo = g[1]
			t.PR, _ = strconv.Atoi(g[2])
		}
		m.Tickets = append(m.Tickets, t)
	}
	sort.Slice(m.Tickets, func(i, j int) bool { return m.Tickets[i].TaskID < m.Tickets[j].TaskID })
	return m
}
