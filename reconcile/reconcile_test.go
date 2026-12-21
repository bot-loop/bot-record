package reconcile

import "testing"

var expect = []Expectation{{Bot: "review", MinRuns: 0}, {Bot: "status-board", MinRuns: 1}}

func TestRun_OK(t *testing.T) {
	r := Run("2026-12-22", expect,
		map[string]int{"review": 5, "status-board": 1},
		map[string]int{"review": 5, "status-board": 1})
	if !r.OK() {
		t.Fatalf("정상인데 문제 보고: %+v", r.Problems)
	}
}

func TestRun_Mismatch(t *testing.T) {
	r := Run("d", expect,
		map[string]int{"review": 5, "status-board": 1},
		map[string]int{"review": 4, "status-board": 1})
	if len(r.Problems) != 1 || r.Problems[0].Kind != Mismatch || r.Problems[0].Bot != "review" {
		t.Fatalf("기록 유실을 못 잡음: %+v", r.Problems)
	}
}

func TestRun_Silent(t *testing.T) {
	r := Run("d", expect, map[string]int{"review": 2}, map[string]int{"review": 2})
	if len(r.Problems) != 1 || r.Problems[0].Kind != Silent || r.Problems[0].Bot != "status-board" {
		t.Fatalf("돌지 않은 예약 봇을 못 잡음: %+v", r.Problems)
	}
}

func TestRun_Unknown(t *testing.T) {
	r := Run("d", expect,
		map[string]int{"review": 1, "status-board": 1, "shadow": 3},
		map[string]int{"review": 1, "status-board": 1})
	var kinds []Kind
	for _, p := range r.Problems {
		kinds = append(kinds, p.Kind)
	}
	if len(r.Problems) != 1 || r.Problems[0].Bot != "shadow" || r.Problems[0].Kind != Unknown {
		t.Fatalf("등록 안 된 봇을 못 잡음: %v %+v", kinds, r.Problems)
	}
}

func TestRun_CollectorDown(t *testing.T) {
	r := Run("d", expect, nil, map[string]int{})
	if r.OK() || len(r.Problems) != len(expect) {
		t.Fatalf("수집 실패를 정상으로 봄: %+v", r.Problems)
	}
	if Run("d", nil, nil, nil).OK() {
		t.Fatal("아무것도 없는 날을 정상으로 봄")
	}
}
