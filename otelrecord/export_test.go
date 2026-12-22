package otelrecord

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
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
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, err)
	}))
	t.Cleanup(func() { otel.SetErrorHandler(nil) })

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
