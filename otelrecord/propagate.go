package otelrecord

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const traceparentKey = "traceparent"

// ContextWithTraceParent는 W3C traceparent 값을 원격 부모로 ctx에 넣는다.
// 값이 비면 ctx를 그대로 돌려준다. 형식이 틀리면 오류다(조용히 새 trace를 만들지 않는다).
func ContextWithTraceParent(ctx context.Context, traceparent string) (context.Context, error) {
	if traceparent == "" {
		return ctx, nil
	}
	ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceparentKey: traceparent})
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return nil, fmt.Errorf("traceparent 형식 오류: %q", traceparent)
	}
	return ctx, nil
}

// TraceParent는 sc를 W3C traceparent 문자열로 쓴다. 유효하지 않은 sc면 빈 문자열.
func TraceParent(sc trace.SpanContext) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(trace.ContextWithSpanContext(context.Background(), sc), carrier)
	return carrier.Get(traceparentKey)
}
