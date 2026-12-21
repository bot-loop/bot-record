// Package reconcile은 하루 단위 대사다. 봇이 스스로 센 호출 수와 기록 저장소(Langfuse 등)에
// 들어간 trace 수를 맞춰 본다. 알림이 없다는 것을 정상으로 보지 않기 위한 장치다.
//
// 세 가지를 문제로 본다.
//   - 불일치: 호출 수와 trace 수가 다름(기록 유실 또는 중복).
//   - 침묵: 예약으로 돌아야 하는 봇이 최소 횟수보다 적게 돌았음.
//   - 모름: 기대 목록에 없는 봇이 기록을 남겼음(등록 안 된 봇).
package reconcile

import (
	"fmt"
	"sort"
)

// Expectation은 봇 하나가 하루에 최소 몇 번 돌아야 하는지다. 호출형 봇은 0.
type Expectation struct {
	Bot     string `json:"bot"`
	MinRuns int    `json:"min_runs"`
}

// Kind는 문제 종류다.
type Kind string

const (
	Mismatch Kind = "mismatch"
	Silent   Kind = "silent"
	Unknown  Kind = "unknown"
)

// Problem은 대사에서 나온 문제 한 건이다.
type Problem struct {
	Bot    string `json:"bot"`
	Kind   Kind   `json:"kind"`
	Calls  int    `json:"calls"`
	Traces int    `json:"traces"`
	Detail string `json:"detail"`
}

// Report는 하루 대사 결과다. Problems가 비어 있어야 정상이다.
type Report struct {
	Day      string
	Problems []Problem
}

// OK는 문제가 하나도 없는지다.
func (r Report) OK() bool { return len(r.Problems) == 0 }

// Run은 봇별 호출 수(calls)와 trace 수(traces)를 기대 목록과 함께 대사한다.
// calls나 traces가 nil이면 그 수집 자체가 실패한 것으로 보고 모든 봇을 문제로 올린다.
func Run(day string, expect []Expectation, calls, traces map[string]int) Report {
	r := Report{Day: day}
	if calls == nil || traces == nil {
		for _, e := range expect {
			r.Problems = append(r.Problems, Problem{Bot: e.Bot, Kind: Silent, Detail: "수집 결과가 없음: 수집기가 멈췄는지 확인"})
		}
		if len(expect) == 0 {
			r.Problems = append(r.Problems, Problem{Kind: Silent, Detail: "수집 결과와 기대 목록이 모두 없음"})
		}
		return r
	}
	known := map[string]bool{}
	for _, e := range expect {
		known[e.Bot] = true
		c, t := calls[e.Bot], traces[e.Bot]
		if c != t {
			r.Problems = append(r.Problems, Problem{Bot: e.Bot, Kind: Mismatch, Calls: c, Traces: t,
				Detail: fmt.Sprintf("호출 %d건, 기록 %d건", c, t)})
		}
		if c < e.MinRuns {
			r.Problems = append(r.Problems, Problem{Bot: e.Bot, Kind: Silent, Calls: c, Traces: t,
				Detail: fmt.Sprintf("최소 %d회 돌아야 하는데 %d회", e.MinRuns, c)})
		}
	}
	seen := map[string]bool{}
	for _, m := range []map[string]int{calls, traces} {
		for bot, n := range m {
			if known[bot] || seen[bot] || n == 0 {
				continue
			}
			seen[bot] = true
			r.Problems = append(r.Problems, Problem{Bot: bot, Kind: Unknown, Calls: calls[bot], Traces: traces[bot],
				Detail: "기대 목록에 없는 봇"})
		}
	}
	sort.Slice(r.Problems, func(i, j int) bool {
		if r.Problems[i].Bot != r.Problems[j].Bot {
			return r.Problems[i].Bot < r.Problems[j].Bot
		}
		return r.Problems[i].Kind < r.Problems[j].Kind
	})
	return r
}
