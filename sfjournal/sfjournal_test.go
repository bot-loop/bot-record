package sfjournal

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// software-factory internal/journal의 runs·steps 스키마(2026-12-22 main)를 그대로 옮긴 것이다.
const runsDDL = `CREATE TABLE runs (
	id          INTEGER PRIMARY KEY,
	task_id     TEXT    NOT NULL,
	title       TEXT    NOT NULL,
	started_at  INTEGER NOT NULL,
	ended_at    INTEGER,
	outcome     TEXT    NOT NULL DEFAULT '',
	attempts    INTEGER NOT NULL DEFAULT 0,
	url         TEXT    NOT NULL DEFAULT '',
	detail      TEXT    NOT NULL DEFAULT '',
	bug         INTEGER NOT NULL DEFAULT 0,
	settled     TEXT    NOT NULL DEFAULT '',
	reminded_at INTEGER NOT NULL DEFAULT 0,
	settled_at  INTEGER NOT NULL DEFAULT 0,
	cost_micros INTEGER NOT NULL DEFAULT 0,
	pushed_sha  TEXT    NOT NULL DEFAULT '',
	merged_head TEXT    NOT NULL DEFAULT '',
	cause       TEXT    NOT NULL DEFAULT '',
	base_sha    TEXT    NOT NULL DEFAULT '',
	ci_sha      TEXT    NOT NULL DEFAULT '',
	merge_sha   TEXT    NOT NULL DEFAULT '',
	reverted_at INTEGER NOT NULL DEFAULT 0,
	merged_at   INTEGER NOT NULL DEFAULT 0,
	factory_version TEXT NOT NULL DEFAULT '',
	agent_version   TEXT NOT NULL DEFAULT ''
);`

const stepsDDL = `CREATE TABLE steps (
	id         INTEGER PRIMARY KEY,
	run_id     INTEGER NOT NULL REFERENCES runs(id),
	attempt    INTEGER NOT NULL,
	name       TEXT    NOT NULL,
	ok         INTEGER NOT NULL,
	detail     TEXT    NOT NULL,
	started_at INTEGER NOT NULL,
	ended_at   INTEGER NOT NULL,
	cost_micros INTEGER NOT NULL DEFAULT 0,
	turns       INTEGER NOT NULL DEFAULT 0,
	model       TEXT    NOT NULL DEFAULT '',
	prompt_sha  TEXT    NOT NULL DEFAULT ''
);`

// newJournal은 임시 폴더에 저널을 만들고 경로를 돌려준다. ddl이 비면 표 둘을 모두 만든다.
func newJournal(t *testing.T, ddl ...string) string {
	t.Helper()
	if len(ddl) == 0 {
		ddl = []string{runsDDL, stepsDDL}
	}
	path := filepath.Join(t.TempDir(), "journal.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range ddl {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestOpen(t *testing.T) {
	t.Run("정상", func(t *testing.T) {
		db, err := Open(newJournal(t))
		if err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
	})
	t.Run("열 없음", func(t *testing.T) {
		noVersion := strings.Replace(runsDDL, "factory_version TEXT NOT NULL DEFAULT '',\n", "", 1)
		_, err := Open(newJournal(t, noVersion, stepsDDL))
		if err == nil || !strings.Contains(err.Error(), "factory_version") {
			t.Fatalf("factory_version이 든 오류가 필요함: %v", err)
		}
	})
	t.Run("settled·merged_head 없음", func(t *testing.T) {
		old := strings.Replace(runsDDL, "settled     TEXT    NOT NULL DEFAULT '',\n", "", 1)
		old = strings.Replace(old, "merged_head TEXT    NOT NULL DEFAULT '',\n", "", 1)
		_, err := Open(newJournal(t, old, stepsDDL))
		if err == nil || !strings.Contains(err.Error(), "settled") || !strings.Contains(err.Error(), "merged_head") {
			t.Fatalf("settled, merged_head가 든 오류가 필요함: %v", err)
		}
	})
	t.Run("열 여러 개 없음", func(t *testing.T) {
		noModel := strings.Replace(stepsDDL, "model       TEXT    NOT NULL DEFAULT '',\n", "", 1)
		noModel = strings.Replace(noModel, "prompt_sha  TEXT    NOT NULL DEFAULT ''", "x TEXT", 1)
		_, err := Open(newJournal(t, runsDDL, noModel))
		if err == nil || !strings.Contains(err.Error(), "model") || !strings.Contains(err.Error(), "prompt_sha") {
			t.Fatalf("없는 열을 모두 담아야 함: %v", err)
		}
	})
	t.Run("표 없음", func(t *testing.T) {
		_, err := Open(newJournal(t, runsDDL))
		if err == nil || !strings.Contains(err.Error(), "steps 표가 없음") {
			t.Fatalf("steps 표가 없다는 오류가 필요함: %v", err)
		}
	})
	t.Run("파일 없음", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "none.db")
		if _, err := Open(path); err == nil {
			t.Fatal("없는 파일을 열었음")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("읽기 전용인데 파일이 생김: %v", err)
		}
	})
	t.Run("경로에 물음표", func(t *testing.T) {
		if _, err := Open(newJournal(t) + "?_pragma=journal_mode(WAL)"); err == nil {
			t.Fatal("? 경로를 받았음")
		}
	})
	t.Run("경로에 샵", func(t *testing.T) {
		if _, err := Open(newJournal(t) + "#x"); err == nil {
			t.Fatal("# 경로를 받았음")
		}
	})
}

func TestOpenReadOnly(t *testing.T) {
	db, err := Open(newJournal(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`INSERT INTO runs (task_id, title, started_at) VALUES ('1', 't', 1)`); err == nil {
		t.Fatal("읽기 전용 연결에 쓰기가 됨")
	}
}

func TestRead(t *testing.T) {
	path := newJournal(t)
	w, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO runs (id, task_id, title, started_at, ended_at, outcome, cause, url, cost_micros) VALUES (2, 'b', 'T2', 20, NULL, '', '', '', 0)`,
		`INSERT INTO runs (id, task_id, title, started_at, ended_at, outcome, cause, url, cost_micros, pushed_sha, merge_sha, factory_version, settled, merged_head) VALUES (1, 'a', 'T1', 10, 15, 'failed', 'timeout', 'u', 7, 'p', 'm', 'v1', 'merged', 'same')`,
		`INSERT INTO steps (run_id, attempt, name, ok, detail, started_at, ended_at, model) VALUES (1, 1, 's2', 0, '', 11, 12, 'm')`,
		`INSERT INTO steps (run_id, attempt, name, ok, detail, started_at, ended_at) VALUES (1, 1, 's1', 1, '', 12, 13)`,
	} {
		if _, err := w.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	runs, err := ReadRuns(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != 1 || runs[1].ID != 2 {
		t.Fatalf("id 순이어야 함: %+v", runs)
	}
	if r := runs[0]; r.Outcome != "failed" || r.Cause != "timeout" || !r.EndedAt.Valid || r.EndedAt.Int64 != 15 ||
		r.CostMicros != 7 || r.PushedSHA != "p" || r.MergeSHA != "m" || r.FactoryVersion != "v1" || r.Settled != "merged" || r.MergedHead != "same" {
		t.Fatalf("열 값이 어긋남: %+v", r)
	}
	if runs[1].EndedAt.Valid {
		t.Fatal("ended_at NULL이 유효로 읽힘")
	}
	steps, err := ReadSteps(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	got := steps[1]
	if len(got) != 2 || got[0].Name != "s2" || got[1].Name != "s1" || got[0].OK || !got[1].OK || got[0].Model != "m" {
		t.Fatalf("run_id별 id 순이어야 함: %+v", got)
	}
}
