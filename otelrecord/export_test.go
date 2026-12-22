package otelrecord

import (
	"compress/gzip"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/bot-loop/bot-record/record"
)

func TestCheckEndpoint(t *testing.T) {
	tests := []struct {
		url     string
		wantErr bool
	}{
		{"http://127.0.0.1:4318/v1/traces", false},
		{"http://localhost:4318/v1/traces", false},
		{"http://[::1]:4318/v1/traces", false},
		{"https://example.com/api/public/otel/v1/traces", false},
		{"http://example.com/v1/traces", true},
		{"http://10.0.0.5:4318/v1/traces", true},
		{"https://example.com", true},
		{"https://example.com/", true},
		{"grpc://127.0.0.1:4317/v1/traces", true},
		{"::bad", true},
	}
	for _, tc := range tests {
		t.Run(tc.url, func(t *testing.T) {
			err := checkEndpoint(tc.url)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkEndpoint(%q) 오류 = %v, 오류 기대 = %v", tc.url, err, tc.wantErr)
			}
		})
	}
}

type received struct {
	method, path, contentType, header string
	bodyLen                           int
}

func TestNewProvider_SendsProtobuf(t *testing.T) {
	ch := make(chan received, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ch <- received{r.Method, r.URL.Path, r.Header.Get("Content-Type"), r.Header.Get("X-Test"), len(b)}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx := context.Background()
	tp, err := NewProvider(ctx, ExportConfig{
		EndpointURL: srv.URL + "/v1/traces",
		Headers:     map[string]string{"X-Test": "1"},
		ServiceName: "t",
	})
	if err != nil {
		t.Fatal(err)
	}
	mustEmit(t, ctx, tp.Tracer("test"), validRun())
	if err := tp.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown 오류: %v", err)
	}
	select {
	case got := <-ch:
		if got.method != http.MethodPost || got.path != "/v1/traces" {
			t.Errorf("요청 = %s %s", got.method, got.path)
		}
		if !strings.HasPrefix(got.contentType, "application/x-protobuf") {
			t.Errorf("Content-Type = %q", got.contentType)
		}
		if got.header != "1" {
			t.Errorf("X-Test = %q", got.header)
		}
		if got.bodyLen == 0 {
			t.Error("본문이 비어 있음")
		}
	default:
		t.Fatal("서버가 요청을 받지 못함")
	}
}

// otlptracehttp는 송신 실패를 Shutdown 반환값이 아니라 otel 전역 오류 처리기로 보고한다.
// 그래서 실패를 성공으로 보고하지 않으려면 호출자가 오류 처리기를 걸어야 한다.
func TestNewProvider_ServerErrorSurfaces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	var mu sync.Mutex
	var reported []error
	prev := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, err)
	}))
	t.Cleanup(func() { otel.SetErrorHandler(prev) })

	ctx := context.Background()
	tp, err := NewProvider(ctx, ExportConfig{
		EndpointURL: srv.URL + "/v1/traces", ServiceName: "t", Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	mustEmit(t, ctx, tp.Tracer("test"), validRun())
	_ = tp.Shutdown(ctx)

	mu.Lock()
	defer mu.Unlock()
	if len(reported) == 0 {
		t.Fatal("400 응답이 오류 처리기로 보고되지 않음")
	}
	if !strings.Contains(reported[0].Error(), "400") {
		t.Errorf("보고된 오류 = %v", reported[0])
	}
}

func TestNewProvider_Rejects(t *testing.T) {
	good := ExportConfig{EndpointURL: "http://127.0.0.1:4318/v1/traces", ServiceName: "t"}
	tests := []struct {
		name string
		mod  func(*ExportConfig)
	}{
		{"서비스 이름 없음", func(c *ExportConfig) { c.ServiceName = "" }},
		{"평문 원격", func(c *ExportConfig) { c.EndpointURL = "http://example.com/v1/traces" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := good
			tc.mod(&c)
			if _, err := NewProvider(context.Background(), c); err == nil {
				t.Error("오류를 기대함")
			}
		})
	}
}

// collector는 OTLP protobuf 본문을 해석해 span을 모으는 가짜 수신기다.
type collector struct {
	url   string
	mu    sync.Mutex
	spans []*tracepb.Span
}

// newCollector는 resp를 응답 본문으로 돌려주는 수신기를 띄운다.
func newCollector(t *testing.T, resp *coltracepb.ExportTraceServiceResponse) *collector {
	t.Helper()
	out, err := proto.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeExport(r)
		if err != nil {
			t.Errorf("요청 해석 실패: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		for _, rs := range req.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				c.spans = append(c.spans, ss.Spans...)
			}
		}
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	c.url = srv.URL + "/v1/traces"
	return c
}

func decodeExport(r *http.Request) (*coltracepb.ExportTraceServiceRequest, error) {
	var body io.Reader = r.Body
	if r.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(r.Body)
		if err != nil {
			return nil, err
		}
		body = zr
	}
	b, err := io.ReadAll(body)
	if err != nil {
		return nil, err
	}
	req := &coltracepb.ExportTraceServiceRequest{}
	return req, proto.Unmarshal(b, req)
}

// export는 NewProvider로 r을 보내고 Shutdown까지 마친 뒤 수신한 span을 돌려준다.
func (c *collector) export(t *testing.T, ctx context.Context, r record.Run) []*tracepb.Span {
	t.Helper()
	tp, err := NewProvider(ctx, ExportConfig{EndpointURL: c.url, ServiceName: "t"})
	if err != nil {
		t.Fatal(err)
	}
	mustEmit(t, ctx, tp.Tracer("test"), r)
	if err := tp.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown 오류: %v", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.spans
}

func wireAttrs(s *tracepb.Span) map[string]*commonpb.AnyValue {
	m := make(map[string]*commonpb.AnyValue, len(s.Attributes))
	for _, kv := range s.Attributes {
		m[kv.Key] = kv.Value
	}
	return m
}

func wireSpan(t *testing.T, spans []*tracepb.Span, name string) *tracepb.Span {
	t.Helper()
	for _, s := range spans {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("수신한 span에 %q 없음", name)
	return nil
}

func TestNewProvider_RecordsUnsampledParent(t *testing.T) {
	ctx, err := ContextWithTraceParent(context.Background(), "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00")
	if err != nil {
		t.Fatal(err)
	}
	spans := newCollector(t, &coltracepb.ExportTraceServiceResponse{}).export(t, ctx, validRun())
	if len(spans) != 3 {
		t.Fatalf("수신 span = %d, 기대 3", len(spans))
	}
	for _, s := range spans {
		if got := hex.EncodeToString(s.TraceId); got != "0af7651916cd43dd8448eb211c80319c" {
			t.Errorf("%s trace id = %s", s.Name, got)
		}
	}
	root := wireSpan(t, spans, "invoke_agent review-bot")
	if got := hex.EncodeToString(root.ParentSpanId); got != "b7ad6b7169203331" {
		t.Errorf("루트의 부모 = %s", got)
	}
}

func TestNewProvider_IgnoresSamplerEnv(t *testing.T) {
	t.Setenv("OTEL_TRACES_SAMPLER", "always_off")
	spans := newCollector(t, &coltracepb.ExportTraceServiceResponse{}).export(t, context.Background(), validRun())
	if len(spans) != 3 {
		t.Fatalf("수신 span = %d, 기대 3", len(spans))
	}
}

func TestNewProvider_KeepsAllSpans(t *testing.T) {
	t.Setenv("OTEL_BSP_MAX_QUEUE_SIZE", "4")
	r := validRun()
	r.Steps = make([]record.Step, 1000)
	for i := range r.Steps {
		r.Steps[i] = record.Step{Name: fmt.Sprintf("step %d", i), Start: t0, End: t0.Add(time.Second)}
	}
	spans := newCollector(t, &coltracepb.ExportTraceServiceResponse{}).export(t, context.Background(), r)
	if len(spans) != 1001 {
		t.Fatalf("수신 span = %d, 기대 1001", len(spans))
	}
}

func TestNewProvider_KeepsAllAttributes(t *testing.T) {
	t.Setenv("OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT", "3")
	t.Setenv("OTEL_SPAN_ATTRIBUTE_VALUE_LENGTH_LIMIT", "4")
	r := validRun()
	r.Attrs[record.Category] = "0123456789"
	for i := range 200 {
		r.Attrs[fmt.Sprintf("bot.extra_%03d", i)] = i
	}
	spans := newCollector(t, &coltracepb.ExportTraceServiceResponse{}).export(t, context.Background(), r)
	root := wireSpan(t, spans, "invoke_agent review-bot")
	attrs := wireAttrs(root)
	for i := range 200 {
		k := fmt.Sprintf("bot.extra_%03d", i)
		if _, ok := attrs[k]; !ok {
			t.Fatalf("속성 %s 없음", k)
		}
	}
	if root.DroppedAttributesCount != 0 {
		t.Errorf("버린 속성 = %d", root.DroppedAttributesCount)
	}
	if got := attrs[record.Category].GetStringValue(); got != "0123456789" {
		t.Errorf("%s = %q", record.Category, got)
	}
}

func TestNewProvider_WireAttributes(t *testing.T) {
	spans := newCollector(t, &coltracepb.ExportTraceServiceResponse{}).export(t, context.Background(), validRun())
	root := wireSpan(t, spans, "invoke_agent review-bot")
	tool := wireSpan(t, spans, "execute_tool read_file")
	model := wireSpan(t, spans, "chat m")

	if got := wireAttrs(root)["bot.id"].GetStringValue(); got != "review-bot" {
		t.Errorf("bot.id = %q", got)
	}
	for _, tc := range []struct {
		span *tracepb.Span
		op   string
	}{{root, "invoke_agent"}, {tool, "execute_tool"}, {model, "chat"}} {
		if got := wireAttrs(tc.span)["gen_ai.operation.name"].GetStringValue(); got != tc.op {
			t.Errorf("%s gen_ai.operation.name = %q", tc.span.Name, got)
		}
	}
	if v, ok := wireAttrs(tool)["bot.tool.readonly"].GetValue().(*commonpb.AnyValue_BoolValue); !ok || !v.BoolValue {
		t.Errorf("bot.tool.readonly = %v", wireAttrs(tool)["bot.tool.readonly"])
	}
	if got := wireAttrs(model)["gen_ai.usage.input_tokens"].GetIntValue(); got != 10 {
		t.Errorf("gen_ai.usage.input_tokens = %d", got)
	}
	if len(root.ParentSpanId) != 0 {
		t.Errorf("루트에 부모가 있음: %x", root.ParentSpanId)
	}
	for _, s := range []*tracepb.Span{tool, model} {
		if hex.EncodeToString(s.ParentSpanId) != hex.EncodeToString(root.SpanId) {
			t.Errorf("%s 부모 = %x, 루트 = %x", s.Name, s.ParentSpanId, root.SpanId)
		}
	}
}

// 일부 거부를 알리는 코드는 라이브러리 안에 있다. 판을 올릴 때 동작이 바뀌는지 본다.
// 전역 오류 처리기를 바꾸므로 t.Parallel()을 쓰지 않는다.
func TestNewProvider_PartialSuccessSurfaces(t *testing.T) {
	var mu sync.Mutex
	var reported []error
	prev := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, err)
	}))
	t.Cleanup(func() { otel.SetErrorHandler(prev) })

	c := newCollector(t, &coltracepb.ExportTraceServiceResponse{
		PartialSuccess: &coltracepb.ExportTracePartialSuccess{RejectedSpans: 1, ErrorMessage: "quota"},
	})
	c.export(t, context.Background(), validRun())

	mu.Lock()
	defer mu.Unlock()
	if len(reported) == 0 || !strings.Contains(reported[0].Error(), "quota") {
		t.Errorf("보고된 오류 = %v", reported)
	}
}
