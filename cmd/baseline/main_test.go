package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func writeJournal(t *testing.T, repoURL string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "journal.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range []string{
		`CREATE TABLE runs (id INTEGER PRIMARY KEY, task_id TEXT NOT NULL, title TEXT NOT NULL, started_at INTEGER NOT NULL, ended_at INTEGER,
			outcome TEXT NOT NULL DEFAULT '', attempts INTEGER NOT NULL DEFAULT 0, url TEXT NOT NULL DEFAULT '', settled TEXT NOT NULL DEFAULT '',
			cost_micros INTEGER NOT NULL DEFAULT 0, pushed_sha TEXT NOT NULL DEFAULT '', merged_head TEXT NOT NULL DEFAULT '',
			cause TEXT NOT NULL DEFAULT '', merge_sha TEXT NOT NULL DEFAULT '', factory_version TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE steps (id INTEGER PRIMARY KEY, run_id INTEGER NOT NULL, attempt INTEGER NOT NULL, name TEXT NOT NULL, ok INTEGER NOT NULL,
			started_at INTEGER NOT NULL, ended_at INTEGER NOT NULL, cost_micros INTEGER NOT NULL DEFAULT 0, model TEXT NOT NULL DEFAULT '', prompt_sha TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO runs (id, task_id, title, started_at, ended_at, outcome, cause) VALUES (1, '1', 't', 86400000, 86400001, 'failed', 'verify_exhausted')`,
		fmt.Sprintf(`INSERT INTO runs (id, task_id, title, started_at, ended_at, outcome, url, settled, merged_head) VALUES (2, '1', 't', 172800000, 172800001, 'published', '%s/pull/9', 'merged', 'same')`, repoURL),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `[]`)
	}))
	defer srv.Close()
	path := writeJournal(t, "https://github.com/o/r")
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"-journal", "sf=" + path, "-journal", "empty=" + writeEmpty(t)}, &out, &errb, "tok", srv.URL)
	if code != 0 {
		t.Fatalf("종료 코드 %d: %s", code, errb.String())
	}
	for _, want := range []string{
		"| sf | 2 | 1970-01-02 ~ 1970-01-03 | 1/2 (50.0%) | 1/1 (100.0%) | 합 1 / 일감 1 (일감당 1.00), 조회 실패 0 |",
		"| empty | 0 | - | 0/0 (표본 없음) | 0/0 (표본 없음) | 합 0 / 일감 0 (표본 없음), 조회 실패 0 |",
		"- 재시도 소진율: 1/2 (50.0%)",
		"- 위키 미답변률: 측정 불가",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q가 없음:\n%s", want, out.String())
		}
	}
}

func writeEmpty(t *testing.T) string {
	t.Helper()
	p := writeJournal(t, "https://github.com/o/r")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`DELETE FROM runs`); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunFailedLookupIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"-journal", "sf=" + writeJournal(t, "https://github.com/o/r")}, &out, &errb, "tok", srv.URL)
	if code != 0 || !strings.Contains(out.String(), "조회 실패 1") || !strings.Contains(out.String(), "조회 실패: sf 일감 1") {
		t.Fatalf("조회 실패를 출력해야 함(code %d):\n%s%s", code, out.String(), errb.String())
	}
}

func TestRunArgErrors(t *testing.T) {
	cases := map[string][]string{
		"저널 없음":  {},
		"형식 틀림":  {"-journal", "nopath"},
		"저널 못 엶": {"-journal", "x=" + filepath.Join(t.TempDir(), "none.db")},
		"모르는 옵션": {"-nope"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run(context.Background(), args, &out, &errb, "tok", ""); code != 2 {
				t.Fatalf("2여야 함: %d\n%s", code, errb.String())
			}
		})
	}
	t.Run("토큰 없음", func(t *testing.T) {
		var out, errb bytes.Buffer
		if code := run(context.Background(), []string{"-journal", "x=y"}, &out, &errb, "", ""); code != 2 {
			t.Fatalf("2여야 함: %d", code)
		}
	})
}
