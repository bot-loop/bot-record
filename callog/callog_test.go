package callog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func trace(n int) string { return fmt.Sprintf("%032x", n) }

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

const day = "2026-12-22"

func TestAppendCount(t *testing.T) {
	noon := at("2026-12-22T12:00:00Z")
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		want    map[string]int
		wantErr string
		noLog   bool
	}{
		{
			name: "정상",
			setup: func(t *testing.T, dir string) {
				mustAppend(t, dir, Entry{"review", trace(1), noon})
				mustAppend(t, dir, Entry{"review", trace(2), noon})
				mustAppend(t, dir, Entry{"status", trace(3), noon})
			},
			want: map[string]int{"review": 2, "status": 1},
		},
		{
			name: "같은 trace 재시도",
			setup: func(t *testing.T, dir string) {
				for range 3 {
					mustAppend(t, dir, Entry{"review", trace(1), noon})
				}
			},
			want: map[string]int{"review": 1},
		},
		{
			name:  "파일 없음",
			setup: func(t *testing.T, dir string) {},
			noLog: true,
		},
		{
			name: "깨진 줄",
			setup: func(t *testing.T, dir string) {
				writeRaw(t, dir, day, "{\n")
			},
			wantErr: "1번째 줄: unexpected end of JSON input",
		},
		{
			name: "다른 날 줄",
			setup: func(t *testing.T, dir string) {
				writeRaw(t, dir, day, `{"bot_id":"review","trace_id":"`+trace(1)+`","at":"2026-12-23T00:00:00Z"}`+"\n")
			},
			wantErr: "1번째 줄",
		},
		{
			name: "빈 줄",
			setup: func(t *testing.T, dir string) {
				line := `{"bot_id":"review","trace_id":"` + trace(1) + `","at":"2026-12-22T01:00:00Z"}`
				writeRaw(t, dir, day, line+"\n\n"+strings.Replace(line, trace(1), trace(2), 1)+"\n")
			},
			want: map[string]int{"review": 2},
		},
		{
			name: "날짜 경계",
			setup: func(t *testing.T, dir string) {
				mustAppend(t, dir, Entry{"review", trace(1), at("2026-12-22T23:59:59Z")})
				mustAppend(t, dir, Entry{"review", trace(2), at("2026-12-23T00:00:00Z")})
			},
			want: map[string]int{"review": 1},
		},
		{
			name: "시간대",
			setup: func(t *testing.T, dir string) {
				mustAppend(t, dir, Entry{"review", trace(1), at("2026-12-23T08:00:00+09:00")})
			},
			want: map[string]int{"review": 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			tt.setup(t, dir)
			got, err := Count(dir, day)
			switch {
			case tt.noLog:
				if !errors.Is(err, ErrNoLog) {
					t.Fatalf("err = %v, ErrNoLog 기대", err)
				}
			case tt.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, %q 포함 기대", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestAppendDayBoundaryFiles(t *testing.T) {
	dir := t.TempDir()
	mustAppend(t, dir, Entry{"review", trace(1), at("2026-12-22T23:59:59Z")})
	mustAppend(t, dir, Entry{"review", trace(2), at("2026-12-23T00:00:00Z")})
	for _, name := range []string{"2026-12-22.jsonl", "2026-12-23.jsonl"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAppendRejects(t *testing.T) {
	noon := at("2026-12-22T12:00:00Z")
	tests := []struct {
		name string
		e    Entry
	}{
		{"BotID 빈 값", Entry{"", trace(1), noon}},
		{"TraceID 짧음", Entry{"review", "abc", noon}},
		{"TraceID 대문자", Entry{"review", strings.Repeat("A", 32), noon}},
		{"TraceID 0 32개", Entry{"review", strings.Repeat("0", 32), noon}},
		{"At 0 값", Entry{"review", trace(1), time.Time{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "log")
			if err := Append(dir, tt.e); err == nil {
				t.Fatal("오류 기대")
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("폴더·파일이 생기면 안 됨: %v", err)
			}
		})
	}
}

func TestCountRejectsInvalidEntry(t *testing.T) {
	dir := t.TempDir()
	writeRaw(t, dir, day, `{"bot_id":"","trace_id":"`+trace(1)+`","at":"2026-12-22T01:00:00Z"}`+"\n")
	if _, err := Count(dir, day); err == nil {
		t.Fatal("오류 기대")
	}
}

func TestAppendConcurrent(t *testing.T) {
	dir := t.TempDir()
	noon := at("2026-12-22T12:00:00Z")
	var wg sync.WaitGroup
	errs := make(chan error, 50)
	for i := 1; i <= 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- Append(dir, Entry{"review", trace(i), noon})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := Count(dir, day)
	if err != nil {
		t.Fatal(err)
	}
	if got["review"] != 50 {
		t.Fatalf("got %v, want review=50", got)
	}
}

func mustAppend(t *testing.T, dir string, e Entry) {
	t.Helper()
	if err := Append(dir, e); err != nil {
		t.Fatal(err)
	}
}

func writeRaw(t *testing.T, dir, day, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, day+".jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
