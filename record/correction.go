package record

import (
	"fmt"
	"slices"
	"time"
)

// 뒤늦은 교정을 보는 창. score revert_or_fix_within_30d, revert_or_fix_within_90d에 쓴다.
const (
	Window30d = 30 * 24 * time.Hour
	Window90d = 90 * 24 * time.Hour
)

// CorrectedWithin은 머지 뒤 window 안(양 끝 포함)에 되돌림이나 후속 수정이 있었는지 판정한다.
// now는 fixes를 모은 시각이다. decided가 false면 아직 판정할 수 없으므로 score를 남기지 않는다.
// 머지 시각이 없거나, 교정이 없는데 창이 아직 안 지난 경우다.
func CorrectedWithin(mergedAt time.Time, fixes []time.Time, now time.Time, window time.Duration) (corrected, decided bool) {
	if mergedAt.IsZero() {
		return false, false
	}
	end := mergedAt.Add(window)
	for _, f := range fixes {
		if !f.Before(mergedAt) && !f.After(end) {
			return true, true
		}
	}
	return false, now.After(end)
}

// Summary는 보고에 함께 내는 평균, 중앙값, 최댓값이다. N이 0이면 나머지 값은 뜻이 없다.
type Summary struct {
	N                 int
	Mean, Median, Max float64
}

// Summarize는 values를 요약한다. values는 바꾸지 않는다.
// 표본이 짝수 개면 중앙값은 가운데 두 값의 평균이다.
func Summarize(values []float64) Summary {
	n := len(values)
	if n == 0 {
		return Summary{}
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	return Summary{
		N:      n,
		Mean:   sum / float64(n),
		Median: (sorted[(n-1)/2] + sorted[n/2]) / 2,
		Max:    sorted[n-1],
	}
}

// String은 세 값을 한 줄로 낸다. 표본이 없으면 0이 아니라 "표본 없음"이다.
func (s Summary) String() string {
	if s.N == 0 {
		return "n=0 (표본 없음)"
	}
	return fmt.Sprintf("n=%d 평균=%.1f 중앙값=%.1f 최댓값=%.1f", s.N, s.Mean, s.Median, s.Max)
}
