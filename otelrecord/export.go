package otelrecord

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// ExportConfig는 OTLP HTTP/protobuf 내보내기 설정이다.
type ExportConfig struct {
	// EndpointURL은 traces 경로까지 적은 전체 주소다. 예: http://127.0.0.1:4318/v1/traces
	EndpointURL string
	// Headers가 nil이면 표준 환경 변수(OTEL_EXPORTER_OTLP_TRACES_HEADERS 등)를 쓴다.
	// 인증 값은 환경 변수로 넘기고 명령줄 인자로 받지 않는다.
	Headers        map[string]string
	ServiceName    string // 필수
	ServiceVersion string
	Timeout        time.Duration // 0이면 라이브러리 기본값
}

// NewProvider는 OTLP HTTP/protobuf exporter를 단 TracerProvider를 만든다.
// 호출자는 끝날 때 Shutdown을 불러 남은 span을 내보내야 한다.
//
// 만든 TracerProvider는 받은 span을 버리지 않는다. 부모의 sampled 플래그와 OTEL_TRACES_SAMPLER에
// 상관없이 모두 기록하고, 속성 개수와 값 길이를 제한하지 않는다.
// 배치 대기열이 차면 span을 끝내는 쪽(Emit)이 자리가 날 때까지 기다린다.
// 이 대기의 상한은 Emit의 Options.Timeout이다. 수신기가 응답하지 않고 span이
// 대기열(기본 2048)과 전송 중인 배치(기본 512)를 넘으면 상한 뒤 ErrEmitTimeout이 난다.
func NewProvider(ctx context.Context, c ExportConfig) (*sdktrace.TracerProvider, error) {
	if c.ServiceName == "" {
		return nil, errors.New("ServiceName이 필요함")
	}
	if err := checkEndpoint(c.EndpointURL); err != nil {
		return nil, err
	}
	opts := []otlptracehttp.Option{otlptracehttp.WithEndpointURL(c.EndpointURL)}
	if c.Headers != nil {
		opts = append(opts, otlptracehttp.WithHeaders(c.Headers))
	}
	if c.Timeout > 0 {
		opts = append(opts, otlptracehttp.WithTimeout(c.Timeout))
	}
	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("OTLP exporter 생성 실패: %w", err)
	}
	attrs := []attribute.KeyValue{attribute.String("service.name", c.ServiceName)}
	if c.ServiceVersion != "" {
		attrs = append(attrs, attribute.String("service.version", c.ServiceVersion))
	}
	res := resource.NewSchemaless(attrs...)
	limits := sdktrace.NewSpanLimits()
	limits.AttributeCountLimit = -1
	limits.AttributeValueLengthLimit = -1
	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp, sdktrace.WithBlocking()),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithRawSpanLimits(limits),
		sdktrace.WithResource(res),
	), nil
}

// checkEndpoint는 WithEndpointURL이 경로를 덧붙이지 않으므로 경로까지 적었는지,
// 평문 http가 루프백으로만 가는지 본다.
func checkEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("엔드포인트 해석 실패: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("엔드포인트 스킴은 http 또는 https")
	}
	if u.Path == "" || u.Path == "/" {
		return errors.New("엔드포인트는 /v1/traces 같은 경로까지 적어야 함")
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return errors.New("평문 http는 루프백 주소에만 허용")
	}
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}
