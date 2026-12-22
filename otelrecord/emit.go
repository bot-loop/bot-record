package otelrecord

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/bot-loop/bot-record/record"
)

// Options는 Emit의 설정이다.
type Options struct {
	// ExternalProviders는 사내 밖 모델 제공자 이름이다. record.Run.Validate에 넘긴다.
	ExternalProviders []string
	// Timeout은 Emit이 span 기록을 기다리는 상한이다. 0 이하면 DefaultEmitTimeout.
	Timeout time.Duration
}

// DefaultEmitTimeout은 Options.Timeout을 비웠을 때의 상한이다.
const DefaultEmitTimeout = 15 * time.Second

// ErrEmitTimeout은 상한 안에 span을 모두 끝내지 못했다는 오류다. 기록이 일부만 나갈 수 있다.
var ErrEmitTimeout = errors.New("span 기록 시간 초과")

// spanPlan은 시작하기 전에 모두 계산해 둔 span 하나다.
type spanPlan struct {
	name       string
	kind       trace.SpanKind
	attrs      []attribute.KeyValue
	start, end time.Time
	errType    string // 비어 있지 않으면 상태 Error의 설명
}

// Emit은 r을 검사한 뒤 tr로 루트 span과 단계 span을 기록하고 루트의 SpanContext를 돌려준다.
// ctx에 원격 부모(traceparent)가 있으면 루트는 그 아래에 붙는다. 같은 일의 재시도를 한 trace로 묶을 때 쓴다.
// 검사에 실패하면 span을 하나도 시작하지 않고 오류를 돌려준다.
//
// span을 끝내는 일이 대기열에 막혀 opt.Timeout을 넘기면 ErrEmitTimeout을 돌려준다.
// 막혀 있던 span 하나는 자리가 나면 대기열에 들어가고, 남은 단계와 루트는 끝내지 않는다.
// ctx 취소는 보지 않는다. 취소된 실행도 기록해야 한다.
func Emit(ctx context.Context, tr trace.Tracer, r record.Run, opt Options) (trace.SpanContext, error) {
	if err := r.Validate(opt.ExternalProviders); err != nil {
		return trace.SpanContext{}, err
	}
	root, err := planRoot(ctx, r)
	if err != nil {
		return trace.SpanContext{}, err
	}
	steps := make([]spanPlan, len(r.Steps))
	for i, s := range r.Steps {
		if steps[i], err = planStep(s); err != nil {
			return trace.SpanContext{}, fmt.Errorf("단계 %d(%s): %w", i, s.Name, err)
		}
	}

	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultEmitTimeout
	}
	// Span.End에는 ctx가 없어 별도 고루틴에서 끝내고 기다리는 쪽에 상한을 둔다.
	var abandoned atomic.Bool
	done := make(chan trace.SpanContext, 1)
	go func() {
		ctx, rootSpan := start(ctx, tr, root)
		for _, p := range steps {
			if abandoned.Load() {
				return
			}
			_, sp := start(ctx, tr, p)
			sp.End(trace.WithTimestamp(p.end))
		}
		if abandoned.Load() {
			return
		}
		rootSpan.End(trace.WithTimestamp(root.end))
		done <- rootSpan.SpanContext()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case sc := <-done:
		return sc, nil
	case <-timer.C:
		abandoned.Store(true)
		return trace.SpanContext{}, fmt.Errorf("%w(%s)", ErrEmitTimeout, timeout)
	}
}

func start(ctx context.Context, tr trace.Tracer, p spanPlan) (context.Context, trace.Span) {
	ctx, sp := tr.Start(ctx, p.name,
		trace.WithTimestamp(p.start), trace.WithSpanKind(p.kind), trace.WithAttributes(p.attrs...))
	if p.errType != "" {
		sp.SetStatus(codes.Error, p.errType)
	}
	return ctx, sp
}

func planRoot(ctx context.Context, r record.Run) (spanPlan, error) {
	attrs, err := attributes(r.Attrs)
	if err != nil {
		return spanPlan{}, err
	}
	bot := r.Attrs[record.BotID].(string)
	p := spanPlan{start: r.Start, end: r.End}
	if _, ok := r.Attrs[record.ProviderName]; ok {
		p.name, p.kind = opInvokeAgent+" "+bot, trace.SpanKindClient
		attrs = append(attrs,
			attribute.String(attrOperationName, opInvokeAgent),
			attribute.String(attrAgentName, bot),
			attribute.String(attrAgentVersion, r.Attrs[record.BotVersion].(string)))
	} else {
		p.name, p.kind = "bot.run "+bot, trace.SpanKindInternal
	}
	attrs = append(attrs, attribute.String(lfObservationType, lfAgent))
	if !trace.SpanContextFromContext(ctx).IsValid() {
		attrs = append(attrs, attribute.String(lfTraceName, bot))
	}
	switch st := r.Attrs[record.ExecutionStatus].(string); st {
	case "failure", "timeout":
		p.errType = st
		attrs = append(attrs, attribute.String(attrErrorType, p.errType))
	}
	p.attrs = attrs
	return p, nil
}

func planStep(s record.Step) (spanPlan, error) {
	attrs, err := attributes(s.Attrs)
	if err != nil {
		return spanPlan{}, err
	}
	p := spanPlan{start: s.Start, end: s.End}
	switch s.Kind() {
	case record.StepTool:
		tool := s.Attrs[record.ToolName].(string)
		p.name, p.kind = opExecuteTool+" "+tool, trace.SpanKindInternal
		attrs = append(attrs,
			attribute.String(attrOperationName, opExecuteTool),
			attribute.String(attrToolName, tool),
			attribute.String("bot.step.name", s.Name),
			attribute.String(lfObservationType, lfTool))
		if s.Attrs[record.ToolResultStatus] == "error" {
			p.errType = "tool_error"
			attrs = append(attrs, attribute.String(attrErrorType, p.errType))
		}
	case record.StepModel:
		p.name, p.kind = opChat+" "+s.Attrs[record.RequestModel].(string), trace.SpanKindClient
		attrs = append(attrs,
			attribute.String(attrOperationName, opChat),
			attribute.String("bot.step.name", s.Name),
			attribute.String(lfObservationType, lfGeneration))
	default:
		p.name, p.kind = s.Name, trace.SpanKindInternal
		attrs = append(attrs, attribute.String(lfObservationType, lfSpan))
	}
	p.attrs = attrs
	return p, nil
}

// attributes는 record.Span을 정렬된 OTel 속성 목록으로 바꾼다.
func attributes(s record.Span) ([]attribute.KeyValue, error) {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]attribute.KeyValue, 0, len(keys))
	for _, k := range keys {
		ok := otelKey(k)
		switch v := s[k].(type) {
		case string:
			out = append(out, attribute.String(ok, v))
		case bool:
			out = append(out, attribute.Bool(ok, v))
		case int:
			out = append(out, attribute.Int(ok, v))
		case int64:
			out = append(out, attribute.Int64(ok, v))
		case float64:
			out = append(out, attribute.Float64(ok, v))
		default:
			return nil, fmt.Errorf("%s 값 타입 %T는 변환할 수 없음", k, v)
		}
	}
	return out, nil
}
