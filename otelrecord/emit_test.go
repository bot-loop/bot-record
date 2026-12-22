package otelrecord

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/bot-loop/bot-record/record"
)

var t0 = time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

func validRun() record.Run {
	return record.Run{
		Attrs: record.Span{
			record.BotID:           "review-bot",
			record.BotVersion:      "0.1.0",
			record.Trigger:         "human",
			record.TaskKey:         "PROJ-1",
			record.ExecutionStatus: "success",
			record.DataScope:       "internal",
			record.ProviderName:    "anthropic",
		},
		Start: t0,
		End:   t0.Add(10 * time.Second),
		Steps: []record.Step{
			{Name: "read file", Start: t0.Add(1 * time.Second), End: t0.Add(2 * time.Second),
				Attrs: record.Span{record.ToolName: "read_file", record.ToolReadonly: true, record.ToolResultStatus: "ok"}},
			{Name: "review", Start: t0.Add(3 * time.Second), End: t0.Add(8 * time.Second),
				Attrs: record.Span{record.ProviderName: "anthropic", record.RequestModel: "m", record.InputTokens: int64(10)}},
		},
	}
}

func newTracer() (*tracetest.SpanRecorder, trace.Tracer) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	return sr, tp.Tracer("test")
}

func attrMap(kvs []attribute.KeyValue) map[attribute.Key]attribute.Value {
	m := make(map[attribute.Key]attribute.Value, len(kvs))
	for _, kv := range kvs {
		m[kv.Key] = kv.Value
	}
	return m
}

func mustEmit(t *testing.T, ctx context.Context, tr trace.Tracer, r record.Run) trace.SpanContext {
	t.Helper()
	sc, err := Emit(ctx, tr, r, Options{})
	if err != nil {
		t.Fatalf("Emit 실패: %v", err)
	}
	return sc
}

func byName(t *testing.T, sr *tracetest.SpanRecorder, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, s := range sr.Ended() {
		if s.Name() == name {
			return s
		}
	}
	t.Fatalf("span %q 없음", name)
	return nil
}

func wantAttr(t *testing.T, s sdktrace.ReadOnlySpan, k string, want attribute.Value) {
	t.Helper()
	got, ok := attrMap(s.Attributes())[attribute.Key(k)]
	if !ok {
		t.Errorf("%s: 속성 %s 없음", s.Name(), k)
		return
	}
	if got != want {
		t.Errorf("%s: 속성 %s = %v, 기대 %v", s.Name(), k, got.AsInterface(), want.AsInterface())
	}
}

func noAttr(t *testing.T, s sdktrace.ReadOnlySpan, k string) {
	t.Helper()
	if _, ok := attrMap(s.Attributes())[attribute.Key(k)]; ok {
		t.Errorf("%s: 속성 %s가 있으면 안 됨", s.Name(), k)
	}
}

func TestEmit_Tree(t *testing.T) {
	sr, tr := newTracer()
	r := validRun()
	mustEmit(t, context.Background(), tr, r)

	if n := len(sr.Ended()); n != 3 {
		t.Fatalf("span 수 = %d, 기대 3", n)
	}
	root := byName(t, sr, "invoke_agent review-bot")
	tool := byName(t, sr, "execute_tool read_file")
	model := byName(t, sr, "chat m")

	if root.SpanKind() != trace.SpanKindClient || root.Parent().IsValid() {
		t.Errorf("루트 종류 %v, 부모 유효 %v", root.SpanKind(), root.Parent().IsValid())
	}
	wantAttr(t, root, "gen_ai.operation.name", attribute.StringValue("invoke_agent"))
	wantAttr(t, root, "gen_ai.agent.name", attribute.StringValue("review-bot"))
	wantAttr(t, root, "gen_ai.agent.version", attribute.StringValue("0.1.0"))
	wantAttr(t, root, "langfuse.trace.name", attribute.StringValue("review-bot"))
	wantAttr(t, root, "langfuse.observation.type", attribute.StringValue("agent"))
	wantAttr(t, root, "bot.task_key", attribute.StringValue("PROJ-1"))

	if tool.SpanKind() != trace.SpanKindInternal || tool.Parent().SpanID() != root.SpanContext().SpanID() {
		t.Errorf("도구 단계 종류 %v, 부모 %v", tool.SpanKind(), tool.Parent().SpanID())
	}
	wantAttr(t, tool, "gen_ai.operation.name", attribute.StringValue("execute_tool"))
	wantAttr(t, tool, "gen_ai.tool.name", attribute.StringValue("read_file"))
	wantAttr(t, tool, "bot.tool.readonly", attribute.BoolValue(true))
	wantAttr(t, tool, "bot.step.name", attribute.StringValue("read file"))
	wantAttr(t, tool, "langfuse.observation.type", attribute.StringValue("tool"))
	noAttr(t, tool, "langfuse.trace.name")

	if model.SpanKind() != trace.SpanKindClient || model.Parent().SpanID() != root.SpanContext().SpanID() {
		t.Errorf("모델 단계 종류 %v, 부모 %v", model.SpanKind(), model.Parent().SpanID())
	}
	wantAttr(t, model, "gen_ai.operation.name", attribute.StringValue("chat"))
	wantAttr(t, model, "gen_ai.usage.input_tokens", attribute.Int64Value(10))
	wantAttr(t, model, "langfuse.observation.type", attribute.StringValue("generation"))

	spans := []struct {
		s          sdktrace.ReadOnlySpan
		start, end time.Time
	}{
		{root, r.Start, r.End},
		{tool, r.Steps[0].Start, r.Steps[0].End},
		{model, r.Steps[1].Start, r.Steps[1].End},
	}
	for _, c := range spans {
		if c.s.SpanContext().TraceID() != root.SpanContext().TraceID() {
			t.Errorf("%s: TraceID가 루트와 다름", c.s.Name())
		}
		if !c.s.StartTime().Equal(c.start) || !c.s.EndTime().Equal(c.end) {
			t.Errorf("%s: 시각 %v~%v, 기대 %v~%v", c.s.Name(), c.s.StartTime(), c.s.EndTime(), c.start, c.end)
		}
	}
}

func TestEmit_OtherStep(t *testing.T) {
	sr, tr := newTracer()
	r := validRun()
	r.Steps = []record.Step{{Name: "classify", Start: t0.Add(time.Second), End: t0.Add(2 * time.Second)}}
	mustEmit(t, context.Background(), tr, r)

	s := byName(t, sr, "classify")
	if s.SpanKind() != trace.SpanKindInternal {
		t.Errorf("종류 = %v", s.SpanKind())
	}
	wantAttr(t, s, "langfuse.observation.type", attribute.StringValue("span"))
	noAttr(t, s, "gen_ai.operation.name")
}

func TestEmit_RootName(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*record.Run)
		want   string
		kind   trace.SpanKind
		genAI  bool
	}{
		{"모델 쓰는 봇", func(r *record.Run) {}, "invoke_agent review-bot", trace.SpanKindClient, true},
		{"규칙만 쓰는 봇", func(r *record.Run) { delete(r.Attrs, record.ProviderName) }, "bot.run review-bot", trace.SpanKindInternal, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sr, tr := newTracer()
			r := validRun()
			c.mutate(&r)
			r.Steps = nil
			mustEmit(t, context.Background(), tr, r)
			root := byName(t, sr, c.want)
			if root.SpanKind() != c.kind {
				t.Errorf("종류 = %v, 기대 %v", root.SpanKind(), c.kind)
			}
			_, has := attrMap(root.Attributes())["gen_ai.operation.name"]
			if has != c.genAI {
				t.Errorf("gen_ai.operation.name 있음 = %v, 기대 %v", has, c.genAI)
			}
			wantAttr(t, root, "langfuse.observation.type", attribute.StringValue("agent"))
		})
	}
}

func TestEmit_Status(t *testing.T) {
	root := []struct {
		status  string
		code    codes.Code
		errType string
	}{
		{"success", codes.Unset, ""},
		{"undecidable", codes.Unset, ""},
		{"failure", codes.Error, "failure"},
		{"timeout", codes.Error, "timeout"},
	}
	for _, c := range root {
		t.Run("루트 "+c.status, func(t *testing.T) {
			sr, tr := newTracer()
			r := validRun()
			r.Attrs[record.ExecutionStatus] = c.status
			mustEmit(t, context.Background(), tr, r)
			s := byName(t, sr, "invoke_agent review-bot")
			if s.Status().Code != c.code {
				t.Errorf("상태 = %v, 기대 %v", s.Status().Code, c.code)
			}
			if c.errType == "" {
				noAttr(t, s, "error.type")
				return
			}
			wantAttr(t, s, "error.type", attribute.StringValue(c.errType))
			if s.Status().Description != c.errType {
				t.Errorf("설명 = %q, 기대 %q", s.Status().Description, c.errType)
			}
		})
	}
	tool := []struct {
		result string
		code   codes.Code
	}{
		{"ok", codes.Unset},
		{"empty", codes.Unset},
		{"error", codes.Error},
	}
	for _, c := range tool {
		t.Run("도구 "+c.result, func(t *testing.T) {
			sr, tr := newTracer()
			r := validRun()
			r.Steps[0].Attrs[record.ToolResultStatus] = c.result
			mustEmit(t, context.Background(), tr, r)
			s := byName(t, sr, "execute_tool read_file")
			if s.Status().Code != c.code {
				t.Errorf("상태 = %v, 기대 %v", s.Status().Code, c.code)
			}
			if c.code == codes.Error {
				wantAttr(t, s, "error.type", attribute.StringValue("tool_error"))
			} else {
				noAttr(t, s, "error.type")
			}
		})
	}
}

func TestEmit_InvalidEmitsNothing(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*record.Run)
		opt    Options
	}{
		{"필수 누락", func(r *record.Run) { delete(r.Attrs, record.TaskKey) }, Options{}},
		{"원문 키", func(r *record.Run) { r.Attrs["gen_ai.input.messages"] = "x" }, Options{}},
		{"단계 시각 밖", func(r *record.Run) { r.Steps[0].Start = r.Start.Add(-time.Second) }, Options{}},
		{"고객 데이터 외부 단계", func(r *record.Run) {
			r.Attrs[record.DataScope] = "customer"
			r.Attrs[record.ProviderName] = "internal"
		}, Options{ExternalProviders: []string{"anthropic"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sr, tr := newTracer()
			r := validRun()
			c.mutate(&r)
			sc, err := Emit(context.Background(), tr, r, c.opt)
			if err == nil {
				t.Fatal("검사 실패를 통과시킴")
			}
			if sc.IsValid() {
				t.Error("실패했는데 SpanContext를 돌려줌")
			}
			if len(sr.Started()) != 0 || len(sr.Ended()) != 0 {
				t.Errorf("span이 기록됨: 시작 %d, 끝 %d", len(sr.Started()), len(sr.Ended()))
			}
		})
	}
}

func TestAttributes_Types(t *testing.T) {
	kvs, err := attributes(record.Span{"a.int": 1, "b.int64": int64(2), "c.float": 1.5, "d.bool": true, "e.str": "s"})
	if err != nil {
		t.Fatal(err)
	}
	want := []attribute.KeyValue{
		attribute.Int("a.int", 1), attribute.Int64("b.int64", 2), attribute.Float64("c.float", 1.5),
		attribute.Bool("d.bool", true), attribute.String("e.str", "s"),
	}
	wantTypes := []attribute.Type{attribute.INT64, attribute.INT64, attribute.FLOAT64, attribute.BOOL, attribute.STRING}
	if len(kvs) != len(want) {
		t.Fatalf("개수 = %d", len(kvs))
	}
	for i, kv := range kvs {
		if kv != want[i] || kv.Value.Type() != wantTypes[i] {
			t.Errorf("%d: %v (%v), 기대 %v (%v)", i, kv, kv.Value.Type(), want[i], wantTypes[i])
		}
	}
	if _, err := attributes(record.Span{"x": []string{"a"}}); err == nil {
		t.Error("[]string 변환을 통과시킴")
	}
}

func TestEmit_AttachedToRemoteParent(t *testing.T) {
	sr, tr := newTracer()
	ctx, err := ContextWithTraceParent(context.Background(), "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	if err != nil {
		t.Fatal(err)
	}
	mustEmit(t, ctx, tr, validRun())
	root := byName(t, sr, "invoke_agent review-bot")
	if got := root.SpanContext().TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("TraceID = %s", got)
	}
	if got := root.Parent().SpanID().String(); got != "00f067aa0ba902b7" {
		t.Errorf("부모 SpanID = %s", got)
	}
	noAttr(t, root, "langfuse.trace.name")
}
