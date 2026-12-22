package otelrecord

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestContextWithTraceParent(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
		valid   bool
	}{
		{"빈 값", "", false, false},
		{"정상", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01", false, true},
		{"깨진 값", "00-xyz", true, false},
		{"모두 0", "00-00000000000000000000000000000000-0000000000000000-01", true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, err := ContextWithTraceParent(context.Background(), c.in)
			if (err != nil) != c.wantErr {
				t.Fatalf("오류 = %v, 기대 오류 %v", err, c.wantErr)
			}
			if err != nil {
				return
			}
			if got := trace.SpanContextFromContext(ctx).IsValid(); got != c.valid {
				t.Errorf("SpanContext 유효 = %v, 기대 %v", got, c.valid)
			}
		})
	}
}

func TestTraceParent_RoundTrip(t *testing.T) {
	_, tr := newTracer()
	sc := mustEmit(t, context.Background(), tr, validRun())

	ctx, err := ContextWithTraceParent(context.Background(), TraceParent(sc))
	if err != nil {
		t.Fatal(err)
	}
	got := trace.SpanContextFromContext(ctx)
	if got.TraceID() != sc.TraceID() || got.SpanID() != sc.SpanID() {
		t.Errorf("왕복 뒤 %v, 기대 %v", got, sc)
	}
	if got := TraceParent(trace.SpanContext{}); got != "" {
		t.Errorf("빈 SpanContext → %q", got)
	}
}
