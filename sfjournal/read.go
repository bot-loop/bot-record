// Package sfjournal은 software-factory의 SQLite 저널을 읽어 record.Run으로 바꾼다.
// software-factory 코드는 가져오지 않고 SQL로 직접 읽는다. 열 이름은 그 저장소 internal/journal의 스키마 기준이다.
package sfjournal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite" // 순수 Go 드라이버, software-factory와 같은 것
)

// RunRow는 runs 표에서 변환에 쓰는 열이다.
type RunRow struct {
	ID             int64
	TaskID, Title  string
	StartedAt      int64 // 밀리초
	EndedAt        sql.NullInt64
	Outcome, Cause string
	Attempts       int64
	URL            string
	CostMicros     int64
	PushedSHA      string
	MergeSHA       string
	FactoryVersion string
	Settled        string // 검토 요청의 결말: merged, closed, 아직이면 빈 값
	MergedHead     string // 병합 때 머리 커밋이 검토 때와 같은지: same, changed, 모르면 빈 값
}

// StepRow는 steps 표에서 변환에 쓰는 열이다.
type StepRow struct {
	RunID      int64
	Attempt    int64
	Name       string
	OK         bool
	StartedAt  int64 // 밀리초
	EndedAt    int64
	CostMicros int64
	Model      string
	PromptSHA  string
}

var runColumns = []string{
	"id", "task_id", "title", "started_at", "ended_at", "outcome", "cause", "attempts",
	"url", "cost_micros", "pushed_sha", "merge_sha", "factory_version", "settled", "merged_head",
}

var stepColumns = []string{
	"run_id", "attempt", "name", "ok", "started_at", "ended_at", "cost_micros", "model", "prompt_sha",
}

// Open은 저널을 읽기 전용으로 연다. 필요한 열이 하나라도 없으면 없는 열 이름을 모두 담은 오류를 돌려준다.
func Open(path string) (*sql.DB, error) {
	if strings.ContainsAny(path, "?#") {
		// _pragma 값은 SQL로 실행되므로 DSN에 사용자 입력의 ?, #를 섞지 않는다.
		return nil, fmt.Errorf("저널 경로에 ? 또는 #를 쓸 수 없음: %q", path)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("저널 열기 실패: %w", err)
	}
	for _, t := range []struct {
		table string
		want  []string
	}{{"runs", runColumns}, {"steps", stepColumns}} {
		if err := checkColumns(db, t.table, t.want); err != nil {
			return nil, errors.Join(err, db.Close())
		}
	}
	return db, nil
}

func checkColumns(db *sql.DB, table string, want []string) error {
	rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return fmt.Errorf("%s 표 확인 실패: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	have := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("%s 표 확인 실패: %w", table, err)
		}
		have[name] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%s 표 확인 실패: %w", table, err)
	}
	if len(have) == 0 {
		return fmt.Errorf("%s 표가 없음", table)
	}
	var missing []string
	for _, c := range want {
		if !have[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s 표에 없는 열: %s", table, strings.Join(missing, ", "))
	}
	return nil
}

// ReadRuns는 실행을 id 순으로 읽는다.
func ReadRuns(ctx context.Context, db *sql.DB) ([]RunRow, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+strings.Join(runColumns, ", ")+" FROM runs ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("runs 읽기 실패: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []RunRow
	for rows.Next() {
		var r RunRow
		if err := rows.Scan(&r.ID, &r.TaskID, &r.Title, &r.StartedAt, &r.EndedAt, &r.Outcome, &r.Cause, &r.Attempts,
			&r.URL, &r.CostMicros, &r.PushedSHA, &r.MergeSHA, &r.FactoryVersion, &r.Settled, &r.MergedHead); err != nil {
			return nil, fmt.Errorf("runs 읽기 실패: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("runs 읽기 실패: %w", err)
	}
	return out, nil
}

// ReadSteps는 단계를 run_id별로 id 순으로 읽는다.
func ReadSteps(ctx context.Context, db *sql.DB) (map[int64][]StepRow, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+strings.Join(stepColumns, ", ")+" FROM steps ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("steps 읽기 실패: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]StepRow{}
	for rows.Next() {
		var s StepRow
		if err := rows.Scan(&s.RunID, &s.Attempt, &s.Name, &s.OK, &s.StartedAt, &s.EndedAt, &s.CostMicros, &s.Model, &s.PromptSHA); err != nil {
			return nil, fmt.Errorf("steps 읽기 실패: %w", err)
		}
		out[s.RunID] = append(out[s.RunID], s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("steps 읽기 실패: %w", err)
	}
	return out, nil
}
