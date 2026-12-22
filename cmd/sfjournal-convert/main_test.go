package main

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/bot-loop/bot-record/record"
)

// software-factory internal/journal 스키마(2026-12-22 main)의 runs·steps다.
const ddl = `CREATE TABLE runs (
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
);
CREATE TABLE steps (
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

// journal은 실행 7 한 건과 단계 한 건이 든 저널을 만든다. stepStart가 실행 시작(1000)보다 앞이면 검사에 실패한다.
func journal(t *testing.T, stepStart int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "journal.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, q := range []string{
		ddl,
		`INSERT INTO runs (id, task_id, title, started_at, ended_at, outcome, factory_version) VALUES (7, '42', 't', 1000, 9000, 'published', 'v1')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO steps (run_id, attempt, name, ok, detail, started_at, ended_at, model) VALUES (7, 1, 'agent', 1, '', ?, 2000, 'claude-x')`, stepStart); err != nil {
		t.Fatal(err)
	}
	return path
}

func exec(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRun(t *testing.T) {
	t.Run("정상 저널", func(t *testing.T) {
		code, out, errs := exec("-journal", journal(t, 1500), "-repository", "o/r", "-trigger", "human")
		if code != 0 || !strings.Contains(out, "runs=1 converted=1 skipped_open=0 missing_version=0 unknown_provider=0 invalid=0") {
			t.Fatalf("code=%d out=%q err=%q", code, out, errs)
		}
	})
	t.Run("검사 실패 실행 하나", func(t *testing.T) {
		code, out, _ := exec("-journal", journal(t, 500), "-repository", "o/r", "-trigger", "human")
		if code != 1 || !strings.Contains(out, "invalid=1") || !strings.Contains(out, "invalid run 7:") {
			t.Fatalf("code=%d out=%q", code, out)
		}
	})
	t.Run("trigger 없음", func(t *testing.T) {
		if code, _, _ := exec("-journal", journal(t, 1500), "-repository", "o/r"); code != 2 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("journal 없음", func(t *testing.T) {
		if code, _, _ := exec("-repository", "o/r", "-trigger", "human"); code != 2 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("저널 파일 없음", func(t *testing.T) {
		code, _, errs := exec("-journal", filepath.Join(t.TempDir(), "none.db"), "-repository", "o/r", "-trigger", "human")
		if code != 2 || !strings.Contains(errs, "복사") {
			t.Fatalf("code=%d err=%q", code, errs)
		}
	})
	t.Run("모르는 outcome", func(t *testing.T) {
		path := journal(t, 1500)
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(`UPDATE runs SET outcome = 'weird'`)
		_ = db.Close()
		if err != nil {
			t.Fatal(err)
		}
		if code, _, errs := exec("-journal", path, "-repository", "o/r", "-trigger", "human"); code != 2 || !strings.Contains(errs, "weird") {
			t.Fatalf("code=%d err=%q", code, errs)
		}
	})
	t.Run("out", func(t *testing.T) {
		outPath := filepath.Join(t.TempDir(), "runs.jsonl")
		code, out, errs := exec("-journal", journal(t, 1500), "-repository", "o/r", "-trigger", "human", "-out", outPath)
		if code != 0 {
			t.Fatalf("code=%d out=%q err=%q", code, out, errs)
		}
		f, err := os.Open(outPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		n := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			r, err := record.DecodeRun(strings.NewReader(sc.Text()))
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Validate(nil); err != nil {
				t.Fatal(err)
			}
			n++
		}
		if n != 1 {
			t.Fatalf("줄 수 %d, 기대 1", n)
		}
	})
	t.Run("out에 검사 실패 실행도 씀", func(t *testing.T) {
		outPath := filepath.Join(t.TempDir(), "runs.jsonl")
		code, _, _ := exec("-journal", journal(t, 500), "-repository", "o/r", "-trigger", "human", "-out", outPath)
		b, err := os.ReadFile(outPath)
		if code != 1 || err != nil || bytes.Count(b, []byte("\n")) != 1 {
			t.Fatalf("code=%d err=%v lines=%d", code, err, bytes.Count(b, []byte("\n")))
		}
	})
}
