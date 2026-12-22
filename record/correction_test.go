package record

import (
	"slices"
	"testing"
	"time"
)

func TestCorrectedWithin(t *testing.T) {
	day := func(n int) time.Time { return t0.AddDate(0, 0, n) }
	type verdict struct{ corrected, decided bool }
	var (
		yes     = verdict{true, true}
		no      = verdict{false, true}
		pending = verdict{false, false}
	)
	cases := []struct {
		name     string
		mergedAt time.Time
		fixes    []time.Time
		now      time.Time
		w30, w90 verdict
	}{
		{"10일 뒤 수정", t0, []time.Time{day(10)}, day(120), yes, yes},
		{"45일 뒤 수정", t0, []time.Time{day(45)}, day(120), no, yes},
		{"120일 뒤 수정", t0, []time.Time{day(120)}, day(121), no, no},
		{"수정 없음", t0, nil, day(120), no, no},
		{"30일 정각", t0, []time.Time{day(30)}, day(120), yes, yes},
		{"30일 직후", t0, []time.Time{day(30).Add(time.Nanosecond)}, day(120), no, yes},
		{"90일 정각", t0, []time.Time{day(90)}, day(120), no, yes},
		{"90일 직후", t0, []time.Time{day(90).Add(time.Nanosecond)}, day(120), no, no},
		{"머지와 같은 시각", t0, []time.Time{t0}, day(120), yes, yes},
		{"머지 전 수정은 제외", t0, []time.Time{day(-1)}, day(120), no, no},
		{"창 밖 수정 뒤에 창 안 수정", t0, []time.Time{day(100), day(5)}, day(120), yes, yes},
		{"창이 안 지남", t0, nil, day(20), pending, pending},
		{"30일 창 끝 시각", t0, nil, day(30), pending, pending},
		{"30일만 지남", t0, nil, day(31), no, pending},
		{"90일 창 끝 시각", t0, nil, day(90), no, pending},
		{"90일 창 끝 직후", t0, nil, day(90).Add(time.Nanosecond), no, no},
		{"창이 안 지났어도 수정 있음", t0, []time.Time{day(3)}, day(4), yes, yes},
		{"머지 시각 없음", time.Time{}, []time.Time{day(1)}, day(120), pending, pending},
	}
	for _, c := range cases {
		for _, w := range []struct {
			window time.Duration
			want   verdict
		}{{Window30d, c.w30}, {Window90d, c.w90}} {
			corrected, decided := CorrectedWithin(c.mergedAt, c.fixes, c.now, w.window)
			if got := (verdict{corrected, decided}); got != w.want {
				t.Errorf("%s (%v): %+v, 기대 %+v", c.name, w.window, got, w.want)
			}
		}
	}
}

func TestSummarize(t *testing.T) {
	cases := []struct {
		name   string
		values []float64
		want   string
	}{
		{"홀수 개", []float64{30, 1, 2}, "n=3 평균=11.0 중앙값=2.0 최댓값=30.0"},
		{"짝수 개", []float64{4, 1, 100, 2}, "n=4 평균=26.8 중앙값=3.0 최댓값=100.0"},
		{"한 개", []float64{7}, "n=1 평균=7.0 중앙값=7.0 최댓값=7.0"},
		{"없음", nil, "n=0 (표본 없음)"},
	}
	for _, c := range cases {
		before := slices.Clone(c.values)
		if got := Summarize(c.values).String(); got != c.want {
			t.Errorf("%s: %q, 기대 %q", c.name, got, c.want)
		}
		if !slices.Equal(c.values, before) {
			t.Errorf("%s: 입력이 바뀜: %v", c.name, c.values)
		}
	}
}
