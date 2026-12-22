package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/bot-loop/bot-record/otelrecord"
	"github.com/bot-loop/bot-record/record"
)

func TestRun(t *testing.T) {
	good, err := os.ReadFile("testdata/run.json")
	if err != nil {
		t.Fatal(err)
	}
	noBotID := strings.Replace(string(good), `"bot.id": "review-bot",`, "", 1)
	if noBotID == string(good) {
		t.Fatal("testdata에서 bot.id를 지우지 못함")
	}
	badUTF8 := strings.Replace(string(good), `"review-bot"`, "\"review-bot\xff\"", 1)
	if badUTF8 == string(good) {
		t.Fatal("testdata에 잘못된 UTF-8을 넣지 못함")
	}
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer bad.Close()

	tests := []struct {
		name       string
		stdin      string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr bool
	}{
		{"정상", string(good), []string{"-endpoint", ok.URL + "/v1/traces", "-service", "t"}, 0, "trace_id=", false},
		{"깨진 JSON", "{", []string{"-endpoint", ok.URL + "/v1/traces", "-service", "t"}, 2, "", true},
		{"잘못된 UTF-8", badUTF8, []string{"-endpoint", ok.URL + "/v1/traces", "-service", "t"}, 2, "", true},
		{"검사 실패", noBotID, []string{"-endpoint", ok.URL + "/v1/traces", "-service", "t"}, 2, "", true},
		{"서버 400", string(good), []string{"-endpoint", bad.URL + "/v1/traces", "-service", "t"}, 1, "", true},
		{"깨진 traceparent", string(good), []string{"-endpoint", ok.URL + "/v1/traces", "-service", "t", "-traceparent", "00-x"}, 2, "", true},
		{"엔드포인트 없음", string(good), []string{"-service", "t"}, 2, "", true},
		{"평문 원격", string(good), []string{"-endpoint", "http://example.com/v1/traces", "-service", "t"}, 2, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), tc.args, sendTimeout, strings.NewReader(tc.stdin), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("종료 코드 = %d, 기대 %d\nstderr: %s", code, tc.wantCode, stderr.String())
			}
			if !strings.HasPrefix(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout = %q", stdout.String())
			}
			if tc.wantStdout == "" && stdout.Len() != 0 {
				t.Errorf("stdout이 비어야 함: %q", stdout.String())
			}
			if tc.wantStderr && stderr.Len() == 0 {
				t.Error("stderr가 비어 있음")
			}
		})
	}
}

func TestRun_TraceParentKeepsTrace(t *testing.T) {
	good, err := os.ReadFile("testdata/run.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(),
		[]string{"-endpoint", srv.URL + "/v1/traces", "-service", "t",
			"-traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"},
		sendTimeout, bytes.NewReader(good), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("종료 코드 %d: %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "trace_id=0af7651916cd43dd8448eb211c80319c ") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

// 503은 재시도 대상이라 상한 안에 송신이 끝나지 않는다. 이때 Shutdown 오류만이 실패를 알린다.
func TestRun_ShutdownTimeout(t *testing.T) {
	good, err := os.ReadFile("testdata/run.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"-endpoint", srv.URL + "/v1/traces", "-service", "t"},
		200*time.Millisecond, bytes.NewReader(good), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("종료 코드 = %d, 기대 1\nstderr: %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout이 비어야 함: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), context.DeadlineExceeded.Error()) {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// 응답 없는 수신기에 대기열과 배치를 넘는 span을 보내면 Emit이 상한에서 끝나고 송신 오류가 된다.
func TestRun_EmitTimeout(t *testing.T) {
	good, err := os.ReadFile("testdata/run.json")
	if err != nil {
		t.Fatal(err)
	}
	var r record.Run
	if err := json.Unmarshal(good, &r); err != nil {
		t.Fatal(err)
	}
	step := record.Step{Name: "step", Start: r.Start, End: r.End}
	r.Steps = make([]record.Step, 3000)
	for i := range r.Steps {
		r.Steps[i] = step
	}
	big, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-release
	}))
	defer srv.Close()
	defer close(release)
	var stdout, stderr bytes.Buffer
	begin := time.Now()
	code := run(context.Background(), []string{"-endpoint", srv.URL + "/v1/traces", "-service", "t"},
		200*time.Millisecond, bytes.NewReader(big), &stdout, &stderr)
	if took := time.Since(begin); took > 5*time.Second {
		t.Errorf("run이 %s 걸림", took)
	}
	if code != 1 {
		t.Fatalf("종료 코드 = %d, 기대 1\nstderr: %s", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout이 비어야 함: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), otelrecord.ErrEmitTimeout.Error()) {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// 전역 오류 처리기를 바꾸므로 t.Parallel()을 쓰지 않는다.
func TestRun_RestoresErrorHandler(t *testing.T) {
	good, err := os.ReadFile("testdata/run.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer srv.Close()

	var got []error
	prev := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { got = append(got, err) }))
	t.Cleanup(func() { otel.SetErrorHandler(prev) })

	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-endpoint", srv.URL + "/v1/traces", "-service", "t"},
		sendTimeout, bytes.NewReader(good), &stdout, &stderr); code != 0 {
		t.Fatalf("종료 코드 %d: %s", code, stderr.String())
	}
	probe := errors.New("probe")
	otel.Handle(probe)
	if len(got) != 1 || !errors.Is(got[0], probe) {
		t.Errorf("이전 처리기가 받은 오류 = %v", got)
	}
}
