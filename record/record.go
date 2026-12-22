// Package record는 모든 봇이 남기는 공통 기록의 속성 이름과 검사를 정한다.
// 원본 정의는 schema/bot-record.yaml이다. OTel·Langfuse로 보내는 변환은 이 패키지 밖에 둔다.
package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// span 속성 이름. OTel GenAI 표준 이름이 있는 것은 그대로 쓴다.
const (
	BotID           = "bot.id"
	BotVersion      = "bot.version"
	Trigger         = "bot.trigger"
	TaskKey         = "bot.task_key"
	ExecutionStatus = "bot.execution_status"
	DataScope       = "bot.data_scope"

	ProviderName  = "gen_ai.provider.name"
	RequestModel  = "gen_ai.request.model"
	ResponseModel = "gen_ai.response.model"
	InputTokens   = "gen_ai.usage.input_tokens"
	OutputTokens  = "gen_ai.usage.output_tokens"

	PromptVersion = "bot.prompt_version"
	RuleID        = "bot.rule_id"
	RuleVersion   = "bot.rule_version"

	Repository = "bot.repository"
	PRNumber   = "bot.pr_number"
	ReviewSHA  = "bot.review_sha"
	MergeSHA   = "bot.merge_sha"

	ChannelID = "bot.channel_id"
	ThreadID  = "bot.thread_id"
	EventID   = "bot.event_id"

	OnBehalfOf = "bot.on_behalf_of"
	ActorChain = "bot.actor_chain"

	Severity       = "bot.severity"
	SeverityRaw    = "bot.severity_raw"
	ExpectedSource = "bot.expected_source"

	ProposedActionKey = "bot.proposed_action"
	ApprovalStatus    = "bot.approval_status"

	ToolName         = "bot.tool.name"
	ToolReadonly     = "bot.tool.readonly"
	ToolResultStatus = "bot.tool.result_status"

	Verified   = "bot.verified"
	Unverified = "bot.unverified"
	Refuted    = "bot.refuted"
	Confidence = "bot.confidence"
	Category   = "bot.category"

	InputRef  = "bot.input_ref"
	OutputRef = "bot.output_ref"

	ApprovedBy        = "bot.approved_by"
	ApprovalBoundSHA  = "bot.approval_bound_sha"
	ApprovalExpiresAt = "bot.approval_expires_at" // RFC 3339 문자열

	ProposalID        = "bot.proposal_id"         // 승인 문서의 proposal_id
	ActionTypeVersion = "bot.action_type_version" // 액션 유형 정의 버전
	Refusal           = "bot.refusal"             // 거부 코드

	ConfigHash    = "bot.config_hash"     // 프롬프트, 스킬, 추론 강도, 모델 설정의 해시
	InputSource   = "bot.input_source"    // 입력 출처
	HumanReviewMs = "bot.human_review_ms" // 사람 검토 시간

	CostUSD   = "bot.cost_usd"
	LatencyMs = "bot.latency_ms"
)

var required = []string{BotID, BotVersion, Trigger, TaskKey, ExecutionStatus, DataScope}

var enums = map[string][]string{
	Trigger:         {"human", "schedule", "interject", "bot"},
	ExecutionStatus: {"success", "failure", "timeout", "undecidable"},
	DataScope:       {"internal", "customer"},
	ExpectedSource:  {"human", "rule", "previous_run"},
	ApprovalStatus:  {"none", "pending", "approved", "rejected", "expired"},
	InputSource:     {"human", "external_text", "other_bot"},

	ToolResultStatus: {"ok", "empty", "error"},
}

// 원문을 담는 OTel GenAI 속성. 기록에는 가린 저장 위치(bot.input_ref·bot.output_ref)만 남긴다.
var contentKeys = []string{
	"gen_ai.input.messages", "gen_ai.output.messages", "gen_ai.system_instructions",
	"gen_ai.tool.definitions", "gen_ai.prompt.variables",
	"gen_ai.tool.call.arguments", "gen_ai.tool.call.result",
	"gen_ai.prompt", "gen_ai.completion",
	"gen_ai.retrieval.documents", "gen_ai.retrieval.query.text",
	"gen_ai.memory.records", "gen_ai.memory.query.text",
}

var intKeys = []string{InputTokens, OutputTokens, PRNumber, LatencyMs, Verified, Unverified, Refuted, HumanReviewMs}

var floatKeys = []string{CostUSD, Confidence}

var stringKeys = []string{
	BotID, BotVersion, Trigger, TaskKey, ExecutionStatus, DataScope,
	ProviderName, RequestModel, ResponseModel,
	PromptVersion, RuleID, RuleVersion,
	Repository, ReviewSHA, MergeSHA,
	ChannelID, ThreadID, EventID,
	OnBehalfOf, ActorChain,
	Severity, SeverityRaw, ExpectedSource,
	ProposedActionKey, ApprovalStatus, ApprovedBy, ApprovalBoundSHA, ApprovalExpiresAt,
	ToolName, ToolResultStatus, Category, InputRef, OutputRef,
	ProposalID, ActionTypeVersion, Refusal,
	ConfigHash, InputSource,
}

// 문자열 속성 가운데 형식이 정해진 것.
var formats = map[string]*regexp.Regexp{
	// 승인 문서 검증기(bot-guard)의 조건: 1~128바이트, 제어 문자 없음.
	ProposalID:        regexp.MustCompile(`^[^\x00-\x1f\x7f-\x{9f}]+$`),
	ActionTypeVersion: regexp.MustCompile(`^[0-9a-f]{16}$`),
	// 코드 하나이거나 validation:<검증 id>. 값이 섞인 오류 문구를 거른다.
	Refusal:    regexp.MustCompile(`^(validation:)?[a-z][a-z0-9_]*$`),
	ConfigHash: regexp.MustCompile(`^[0-9a-f]{16}$`),
}

// Span은 봇 실행 한 번의 사실이다.
type Span map[string]any

// Validate는 필수 속성, 키 이름, 값 타입, 열거값, 고객 데이터와 모델 조합을 검사한다.
// externalProviders는 사내 밖 모델 제공자 이름이다. 고객 데이터를 그쪽으로 보낸 기록은 거부한다.
func (s Span) Validate(externalProviders []string) error {
	errs := s.check(true)
	if s[DataScope] == "customer" {
		if p, _ := s[ProviderName].(string); contains(externalProviders, p) {
			errs = append(errs, fmt.Errorf("고객 데이터를 외부 모델 제공자 %q로 보낸 기록", p))
		}
	}
	return errors.Join(errs...)
}

// check는 Validate에서 고객 데이터 검사를 뺀 나머지다.
// requireCore가 false면 필수 속성 여섯 개를 요구하지 않는다(단계 속성용).
func (s Span) check(requireCore bool) []error {
	var errs []error
	if requireCore {
		for _, k := range required {
			v, ok := s[k]
			if !ok || v == "" || v == nil {
				errs = append(errs, fmt.Errorf("필수 속성 없음: %s", k))
			}
		}
	}
	for _, k := range sortedKeys(s) {
		if !strings.HasPrefix(k, "bot.") && !strings.HasPrefix(k, "gen_ai.") {
			errs = append(errs, fmt.Errorf("허용 밖 속성 이름: %s", k))
			continue
		}
		if contains(contentKeys, k) {
			errs = append(errs, fmt.Errorf("원문 속성은 기록하지 않음, bot.input_ref·bot.output_ref를 쓸 것: %s", k))
			continue
		}
		if err := checkValue(k, s[k]); err != nil {
			errs = append(errs, err)
		}
	}
	keys := make([]string, 0, len(enums))
	for k := range enums {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, ok := s[k]
		if !ok {
			continue
		}
		str, _ := v.(string)
		if !contains(enums[k], str) {
			errs = append(errs, fmt.Errorf("%s 값이 허용 목록 밖: %v (허용: %s)", k, v, strings.Join(enums[k], ", ")))
		}
	}
	if raw, ok := s[ProposedActionKey]; ok {
		str, _ := raw.(string)
		if _, err := ParseAction(str); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func sortedKeys(s Span) []string {
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkValue는 값의 Go 타입과 범위를 본다. 표에 없는 키는 스칼라 타입이면 통과시킨다.
func checkValue(k string, v any) error {
	switch {
	case contains(intKeys, k):
		n, ok := asInt(v)
		if !ok {
			return typeError(k, v, "int 또는 int64")
		}
		if n < 0 {
			return fmt.Errorf("%s 값이 음수: %d", k, n)
		}
	case contains(floatKeys, k):
		f, ok := asFloat(v)
		if !ok {
			return typeError(k, v, "float64, int 또는 int64")
		}
		if !(f >= 0) {
			return fmt.Errorf("%s 값이 0 미만: %v", k, f)
		}
		if k == Confidence && f > 1 {
			return fmt.Errorf("%s 값이 1 초과: %v", k, f)
		}
	case k == ToolReadonly:
		if _, ok := v.(bool); !ok {
			return typeError(k, v, "bool")
		}
	case contains(stringKeys, k):
		str, ok := v.(string)
		if !ok {
			return typeError(k, v, "string")
		}
		if k == ApprovalExpiresAt {
			if _, err := time.Parse(time.RFC3339, str); err != nil {
				return fmt.Errorf("%s 값이 RFC 3339 형식이 아님: %q", k, str)
			}
		}
		// 정규식은 잘못된 UTF-8 바이트를 U+FFFD로 읽어 통과시키므로 따로 본다.
		if re, ok := formats[k]; ok && (!utf8.ValidString(str) || !re.MatchString(str)) {
			return fmt.Errorf("%s 값 형식이 틀림: %q", k, str)
		}
		if k == ProposalID && len(str) > 128 {
			return fmt.Errorf("%s 값이 128바이트 초과: %d바이트", k, len(str))
		}
	default:
		switch v.(type) {
		case string, bool, int, int64, float64:
		default:
			return typeError(k, v, "string, bool, int, int64 또는 float64")
		}
	}
	return nil
}

func typeError(k string, v any, want string) error {
	return fmt.Errorf("%s 값 타입이 %T, 필요한 타입: %s", k, v, want)
}

func asInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	}
	return 0, false
}

func asFloat(v any) (float64, bool) {
	if f, ok := v.(float64); ok {
		return f, true
	}
	n, ok := asInt(v)
	return float64(n), ok
}

// ProposedAction은 봇이 낼 수 있는 유일한 변경 형태다. 실행 권한은 없고 approval 게이트를 거친다.
type ProposedAction struct {
	Action string `json:"action"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

// ParseAction은 bot.proposed_action 값을 읽고 세 칸이 모두 있는지 본다.
func ParseAction(s string) (ProposedAction, error) {
	var a ProposedAction
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return a, fmt.Errorf("bot.proposed_action 해석 실패: %w", err)
	}
	if a.Action == "" || a.Target == "" || a.Reason == "" {
		return a, errors.New("bot.proposed_action에 action, target, reason이 모두 있어야 함")
	}
	return a, nil
}

// FindingLabel은 리뷰 지적 하나에 사람이 붙이는 판정이다(finding_label Score).
type FindingLabel string

const (
	TruePositive         FindingLabel = "true_positive"
	SeverityOverrated    FindingLabel = "severity_overrated"
	FalsePositive        FindingLabel = "false_positive"
	Duplicate            FindingLabel = "duplicate"
	InsufficientEvidence FindingLabel = "insufficient_evidence"
	Missed               FindingLabel = "missed"
)

// Valid는 정해진 여섯 값 가운데 하나인지 본다.
func (l FindingLabel) Valid() bool {
	switch l {
	case TruePositive, SeverityOverrated, FalsePositive, Duplicate, InsufficientEvidence, Missed:
		return true
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
