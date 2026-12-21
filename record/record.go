// Package record는 모든 봇이 남기는 공통 기록의 속성 이름과 검사를 정한다.
// 원본 정의는 schema/bot-record.yaml이다. OTel·Langfuse로 보내는 변환은 이 패키지 밖에 둔다.
package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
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
)

var required = []string{BotID, BotVersion, Trigger, TaskKey, ExecutionStatus, DataScope}

var enums = map[string][]string{
	Trigger:         {"human", "schedule", "interject", "bot"},
	ExecutionStatus: {"success", "failure", "timeout", "undecidable"},
	DataScope:       {"internal", "customer"},
	ExpectedSource:  {"human", "rule", "previous_run"},
	ApprovalStatus:  {"none", "pending", "approved", "rejected", "expired"},
}

// Span은 봇 실행 한 번의 사실이다.
type Span map[string]any

// Validate는 필수 속성, 열거값, 고객 데이터와 모델 조합을 검사한다.
// externalProviders는 사내 밖 모델 제공자 이름이다. 고객 데이터를 그쪽으로 보낸 기록은 거부한다.
func (s Span) Validate(externalProviders []string) error {
	var errs []error
	for _, k := range required {
		v, ok := s[k]
		if !ok || v == "" || v == nil {
			errs = append(errs, fmt.Errorf("필수 속성 없음: %s", k))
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
	if s[DataScope] == "customer" {
		if p, _ := s[ProviderName].(string); contains(externalProviders, p) {
			errs = append(errs, fmt.Errorf("고객 데이터를 외부 모델 제공자 %q로 보낸 기록", p))
		}
	}
	if raw, ok := s[ProposedActionKey]; ok {
		str, _ := raw.(string)
		if _, err := ParseAction(str); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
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
