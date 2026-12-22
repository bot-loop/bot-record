package otelrecord

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/bot-loop/bot-record/record"
)

func TestEmit_TimesOutOnUnresponsiveReceiver(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(srv.Close)

	ctx := context.Background()
	tp, err := NewProvider(ctx, ExportConfig{EndpointURL: srv.URL + "/v1/traces", ServiceName: "t"})
	if err != nil {
		t.Fatal(err)
	}
	// 수신기를 풀어 남은 전송을 끝낸다. 그 오류는 이 테스트의 대상이 아니다.
	t.Cleanup(func() {
		close(release)
		_ = tp.Shutdown(ctx)
	})
	r := validRun()
	r.Steps = make([]record.Step, 3000) // 대기열 2048 + 전송 중 배치 512를 넘긴다.
	for i := range r.Steps {
		r.Steps[i] = record.Step{Name: fmt.Sprintf("step %d", i), Start: t0, End: t0.Add(time.Second)}
	}
	begin := time.Now()
	sc, err := Emit(ctx, tp.Tracer("test"), r, Options{Timeout: 300 * time.Millisecond})
	if took := time.Since(begin); took > 5*time.Second {
		t.Errorf("Emit이 %s 걸림", took)
	}
	if !errors.Is(err, ErrEmitTimeout) {
		t.Fatalf("오류 = %v, 기대 ErrEmitTimeout", err)
	}
	if sc.IsValid() {
		t.Errorf("실패인데 SpanContext를 돌려줌: %v", sc)
	}
}

// stuck은 앞의 pass개를 끝낸 뒤 release가 닫힐 때까지 span 끝내기를 막는다.
type stuck struct {
	sdktrace.SpanProcessor
	pass    int32
	release chan struct{}
	ended   *atomic.Int32
}

func (s stuck) OnStart(context.Context, sdktrace.ReadWriteSpan) {}
func (s stuck) OnEnd(sdktrace.ReadOnlySpan) {
	if s.ended.Load() >= s.pass {
		<-s.release
	}
	s.ended.Add(1)
}
func (s stuck) Shutdown(context.Context) error { return nil }

func TestEmit_Timeout(t *testing.T) {
	tests := []struct {
		name string
		opt  time.Duration
		want time.Duration
		pass int32
	}{
		{"지정", time.Second, time.Second, 0},
		{"0은 기본값", 0, DefaultEmitTimeout, 0},
		{"음수는 기본값", -1, DefaultEmitTimeout, 0},
		{"마지막 단계에서 막힘", time.Second, time.Second, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := stuck{pass: tc.pass, release: make(chan struct{}), ended: new(atomic.Int32)}
				tr := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(p)).Tracer("test")
				// 취소된 ctx여도 상한까지 기다린다.
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				begin := time.Now()
				_, err := Emit(ctx, tr, validRun(), Options{Timeout: tc.opt})
				if got := time.Since(begin); got != tc.want {
					t.Errorf("대기 = %s, 기대 %s", got, tc.want)
				}
				if !errors.Is(err, ErrEmitTimeout) {
					t.Errorf("오류 = %v", err)
				}
				// 막혀 있던 span까지만 끝나고 남은 단계와 루트는 끝내지 않는다.
				close(p.release)
				synctest.Wait()
				if n := p.ended.Load(); n != tc.pass+1 {
					t.Errorf("끝난 span = %d, 기대 %d", n, tc.pass+1)
				}
			})
		})
	}
}
