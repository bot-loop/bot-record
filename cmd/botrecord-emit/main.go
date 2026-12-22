// botrecord-emit는 JSON 실행 기록 한 건을 OTLP HTTP로 보낸다.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/bot-loop/bot-record/otelrecord"
	"github.com/bot-loop/bot-record/record"
)

// sendTimeout은 Emit의 대기와 남은 span 내보내기에 각각 두는 상한이다.
const sendTimeout = 15 * time.Second

func main() {
	os.Exit(run(context.Background(), os.Args[1:], sendTimeout, os.Stdin, os.Stdout, os.Stderr))
}

// run은 종료 코드를 돌려준다. 0: 송신 성공, 1: 송신 오류, 2: 옵션·입력·검사 오류.
func run(ctx context.Context, args []string, timeout time.Duration, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("botrecord-emit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	endpoint := fs.String("endpoint", "", "OTLP HTTP traces 주소(경로 포함). 인증 헤더는 OTEL_EXPORTER_OTLP_TRACES_HEADERS로 넘김")
	service := fs.String("service", "", "service.name")
	traceparent := fs.String("traceparent", "", "W3C traceparent. 있으면 그 trace 아래에 붙음")
	external := fs.String("external", "", "사내 밖 모델 제공자 이름(쉼표로 구분)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *endpoint == "" || *service == "" {
		say(stderr, "-endpoint와 -service가 필요함\n")
		return 2
	}
	r, err := record.DecodeRun(stdin)
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	var providers []string
	if *external != "" {
		providers = strings.Split(*external, ",")
	}
	ctx, err = otelrecord.ContextWithTraceParent(ctx, *traceparent)
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	tp, err := otelrecord.NewProvider(ctx, otelrecord.ExportConfig{EndpointURL: *endpoint, ServiceName: *service})
	if err != nil {
		say(stderr, "%v\n", err)
		return 2
	}
	// otlptracehttp는 송신 실패를 Shutdown이 아니라 전역 오류 처리기로만 알린다.
	// 처리기로 모아 두지 않으면 실패를 성공으로 보고하게 된다.
	var mu sync.Mutex
	var sendErrs []error
	prev := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		sendErrs = append(sendErrs, err)
	}))
	defer otel.SetErrorHandler(prev)

	sc, emitErr := otelrecord.Emit(ctx, tp.Tracer("botrecord-emit"), r, otelrecord.Options{ExternalProviders: providers, Timeout: timeout})
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	shutErr := tp.Shutdown(sctx)
	if emitErr != nil && !errors.Is(emitErr, otelrecord.ErrEmitTimeout) {
		say(stderr, "%v\n", emitErr)
		return 2
	}
	mu.Lock()
	defer mu.Unlock()
	if err := errors.Join(append(sendErrs, emitErr, shutErr)...); err != nil {
		say(stderr, "송신 실패: %v\n", err)
		return 1
	}
	say(stdout, "trace_id=%s span_id=%s\n", sc.TraceID(), sc.SpanID())
	return 0
}

func say(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
