package reconcile

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/bot-loop/bot-record/callog"
)

func TestFileTraces(t *testing.T) {
	day, err := ParseDay("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		content *string
		want    map[string]int
		wantErr bool
	}{
		{"정상", ptr(`{"day":"2026-12-22","traces":{"review":5}}`), map[string]int{"review": 5}, false},
		{"날짜 다름", ptr(`{"day":"2026-12-21","traces":{"review":5}}`), nil, true},
		{"모르는 필드", ptr(`{"day":"2026-12-22","traces":{},"extra":1}`), nil, true},
		{"음수", ptr(`{"day":"2026-12-22","traces":{"review":-1}}`), nil, true},
		{"파일 없음", nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "traces.json")
			if tt.content != nil {
				if err := os.WriteFile(path, []byte(*tt.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := FileTraces{Path: path}.CountTraces(context.Background(), day)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCallLog(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	if err := callog.Append(dir, callog.Entry{BotID: "review", TraceID: "00000000000000000000000000000001", At: at}); err != nil {
		t.Fatal(err)
	}
	day, err := ParseDay("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	got, err := CallLog{Dir: dir}.CountCalls(context.Background(), day)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]int{"review": 1}) {
		t.Fatalf("got %v", got)
	}
}

func ptr(s string) *string { return &s }
