package record

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"time"
)

// Run은 봇 실행 한 번이다. trace 하나의 루트 span과 그 아래 단계가 된다.
type Run struct {
	Attrs Span      `json:"attrs"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Steps []Step    `json:"steps,omitempty"`
}

// Step은 실행 안의 단계 하나다. 도구 호출, 모델 호출, 그 밖의 단계 셋 중 하나다.
type Step struct {
	Name  string    `json:"name"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Attrs Span      `json:"attrs,omitempty"`
}

// StepKind는 단계 종류다. 속성으로 정한다.
type StepKind int

const (
	StepOther StepKind = iota
	StepTool           // Attrs에 bot.tool.name이 있음
	StepModel          // bot.tool.name이 없고 gen_ai.request.model이 있음
)

// Kind는 단계 속성으로 종류를 정한다. 도구 이름이 있으면 모델 속성이 함께 있어도 도구 단계다.
func (s Step) Kind() StepKind {
	if _, ok := s.Attrs[ToolName]; ok {
		return StepTool
	}
	if _, ok := s.Attrs[RequestModel]; ok {
		return StepModel
	}
	return StepOther
}

// Validate는 루트 속성, 시각, 단계를 모두 검사한다.
func (r Run) Validate(externalProviders []string) error {
	var errs []error
	if err := r.Attrs.Validate(externalProviders); err != nil {
		errs = append(errs, err)
	}
	errs = append(errs, checkSpan("실행", r.Start, r.End)...)
	for i, s := range r.Steps {
		prefix := fmt.Sprintf("단계 %d(%s): ", i, s.Name)
		var stepErrs []error
		if s.Name == "" {
			stepErrs = append(stepErrs, errors.New("단계 이름 없음"))
		}
		stepErrs = append(stepErrs, checkSpan("단계", s.Start, s.End)...)
		if !s.Start.IsZero() && !s.End.IsZero() && (s.Start.Before(r.Start) || s.End.After(r.End)) {
			stepErrs = append(stepErrs, errors.New("단계 시각이 실행 시각 밖"))
		}
		stepErrs = append(stepErrs, s.Attrs.check(false)...)
		stepErrs = append(stepErrs, s.kindErrors()...)
		for _, err := range stepErrs {
			errs = append(errs, fmt.Errorf("%s%w", prefix, err))
		}
		if r.Attrs[DataScope] == "customer" {
			if p, _ := s.Attrs[ProviderName].(string); contains(externalProviders, p) {
				errs = append(errs, fmt.Errorf("단계 %d: 고객 데이터를 외부 모델 제공자 %q로 보낸 기록", i, p))
			}
		}
	}
	return errors.Join(errs...)
}

func checkSpan(label string, start, end time.Time) []error {
	var errs []error
	if start.IsZero() {
		errs = append(errs, fmt.Errorf("%s 시작 시각 없음", label))
	}
	if end.IsZero() {
		errs = append(errs, fmt.Errorf("%s 끝 시각 없음", label))
	}
	if end.Before(start) {
		errs = append(errs, fmt.Errorf("%s 끝이 시작보다 이름", label))
	}
	return errs
}

func (s Step) kindErrors() []error {
	var errs []error
	switch s.Kind() {
	case StepTool:
		if _, ok := s.Attrs[ToolReadonly]; !ok {
			errs = append(errs, errors.New("도구 단계에 bot.tool.readonly 없음"))
		}
		if _, ok := s.Attrs[ToolResultStatus]; !ok {
			errs = append(errs, errors.New("도구 단계에 bot.tool.result_status 없음"))
		}
	case StepModel:
		if p, _ := s.Attrs[ProviderName].(string); p == "" {
			errs = append(errs, errors.New("모델 단계에 gen_ai.provider.name 없음"))
		}
	}
	return errs
}

// DecodeRun은 JSON 한 건을 Run으로 읽는다. 숫자는 정수면 int64, 아니면 float64로 바꾼다.
// 잘못된 UTF-8 바이트와 짝 없는 서로게이트 이스케이프는 거부한다. Validate는 부르지 않는다.
func DecodeRun(rd io.Reader) (Run, error) {
	data, err := io.ReadAll(rd)
	if err != nil {
		return Run{}, fmt.Errorf("실행 기록 읽기 실패: %w", err)
	}
	var r Run
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&r); err != nil {
		return Run{}, fmt.Errorf("실행 기록 해석 실패: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Run{}, errors.New("실행 기록 해석 실패: 값이 더 있음, 한 건만 받음")
	}
	// encoding/json은 위의 두 입력을 U+FFFD로 바꿔 읽어 Validate의 UTF-8 검사가 보지 못한다.
	if !jsontext.Value(data).IsValid(jsontext.AllowDuplicateNames(true)) {
		return Run{}, errors.New("실행 기록 해석 실패: 잘못된 UTF-8 또는 짝 없는 서로게이트")
	}
	if err := convertNumbers(r.Attrs); err != nil {
		return Run{}, err
	}
	for i := range r.Steps {
		if err := convertNumbers(r.Steps[i].Attrs); err != nil {
			return Run{}, fmt.Errorf("단계 %d: %w", i, err)
		}
	}
	return r, nil
}

func convertNumbers(s Span) error {
	for k, v := range s {
		n, ok := v.(json.Number)
		if !ok {
			continue
		}
		if i, err := n.Int64(); err == nil {
			s[k] = i
			continue
		}
		f, err := n.Float64()
		if err != nil {
			return fmt.Errorf("%s 숫자를 읽을 수 없음: %w", k, err)
		}
		s[k] = f
	}
	return nil
}
