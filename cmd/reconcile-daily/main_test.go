package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func copyTestdata(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir("testdata", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("testdata", path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun(t *testing.T) {
	fixedNow := func() time.Time { return time.Date(2026, 12, 23, 0, 30, 0, 0, time.UTC) }
	tests := []struct {
		name     string
		prepare  func(t *testing.T, dir string)
		args     func(dir string) []string
		wantCode int
		wantOut  []string
	}{
		{
			name:     "정상",
			wantCode: 0,
			wantOut:  []string{"day=2026-12-22 ok=true problems=0\n"},
		},
		{
			name: "trace 1건 뺌",
			prepare: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "traces.json"), `{"day":"2026-12-22","traces":{"review":4}}`)
			},
			wantCode: 1,
			wantOut:  []string{"ok=false problems=1", "mismatch bot=review calls=5 traces=4"},
		},
		{
			name: "호출 기록 폴더 없음",
			args: func(dir string) []string {
				return []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/nope", "-traces-file", dir + "/traces.json", "-day", "2026-12-22"}
			},
			wantCode: 1,
			wantOut:  []string{"error 호출 수 수집:"},
		},
		{
			name: "trace 파일 없음",
			args: func(dir string) []string {
				return []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/calls", "-traces-file", dir + "/nope.json", "-day", "2026-12-22"}
			},
			wantCode: 1,
			wantOut:  []string{"error trace 수 수집:"},
		},
		{
			name: "기대 목록 깨짐",
			prepare: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "expect.json"), `[{"bot":1}]`)
			},
			wantCode: 2,
		},
		{
			name: "기대 목록 모르는 필드",
			prepare: func(t *testing.T, dir string) {
				write(t, filepath.Join(dir, "expect.json"), `[{"bot":"a","min":1}]`)
			},
			wantCode: 2,
		},
		{
			name: "day 형식 오류",
			args: func(dir string) []string {
				return []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/calls", "-traces-file", dir + "/traces.json", "-day", "2026/12/22"}
			},
			wantCode: 2,
		},
		{
			name: "필수 인자 없음",
			args: func(dir string) []string {
				return []string{"-expect", dir + "/expect.json"}
			},
			wantCode: 2,
		},
		{
			name: "등록 안 된 봇",
			prepare: func(t *testing.T, dir string) {
				f, err := os.OpenFile(filepath.Join(dir, "calls", "2026-12-22.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
				if err != nil {
					t.Fatal(err)
				}
				_, werr := f.WriteString(`{"bot_id":"shadow","trace_id":"` + strings.Repeat("a", 32) + `","at":"2026-12-22T09:00:00Z"}` + "\n")
				if err := errors.Join(werr, f.Close()); err != nil {
					t.Fatal(err)
				}
			},
			wantCode: 1,
			wantOut:  []string{"unknown bot=shadow"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := copyTestdata(t)
			if tt.prepare != nil {
				tt.prepare(t, dir)
			}
			args := []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/calls", "-traces-file", dir + "/traces.json"}
			if tt.args != nil {
				args = tt.args(dir)
			}
			var stdout bytes.Buffer
			code := run(context.Background(), args, fixedNow, &stdout, io.Discard)
			if code != tt.wantCode {
				t.Fatalf("종료 코드 %d, want %d\n%s", code, tt.wantCode, stdout.String())
			}
			for _, w := range tt.wantOut {
				if !strings.Contains(stdout.String(), w) {
					t.Errorf("출력에 %q 없음:\n%s", w, stdout.String())
				}
			}
		})
	}
}

func TestRunDefaultDayIsYesterdayUTC(t *testing.T) {
	dir := copyTestdata(t)
	now := func() time.Time { return time.Date(2026, 12, 23, 0, 30, 0, 0, time.UTC) }
	var stdout bytes.Buffer
	code := run(context.Background(), []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/calls", "-traces-file", dir + "/traces.json"}, now, &stdout, io.Discard)
	if code != 0 || !strings.HasPrefix(stdout.String(), "day=2026-12-22 ") {
		t.Fatalf("code %d, out %q", code, stdout.String())
	}
}

func TestRunJSON(t *testing.T) {
	dir := copyTestdata(t)
	write(t, filepath.Join(dir, "traces.json"), `{"day":"2026-12-22","traces":{"review":4}}`)
	var stdout bytes.Buffer
	code := run(context.Background(), []string{"-expect", dir + "/expect.json", "-calls-dir", dir + "/calls", "-traces-file", dir + "/traces.json", "-day", "2026-12-22", "-json"}, time.Now, &stdout, io.Discard)
	if code != 1 {
		t.Fatalf("종료 코드 %d", code)
	}
	var got struct {
		Day      string `json:"day"`
		OK       bool   `json:"ok"`
		Problems []struct {
			Bot    string `json:"bot"`
			Kind   string `json:"kind"`
			Calls  int    `json:"calls"`
			Traces int    `json:"traces"`
		} `json:"problems"`
		Errors []string `json:"errors"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || got.Day != "2026-12-22" || len(got.Problems) != 1 || got.Problems[0].Kind != "mismatch" || len(got.Errors) != 0 {
		t.Fatalf("got %+v", got)
	}
}
