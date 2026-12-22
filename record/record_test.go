package record

import (
	"strings"
	"testing"
)

func valid() Span {
	return Span{
		BotID:           "review-bot",
		BotVersion:      "0.1.0",
		Trigger:         "human",
		TaskKey:         "PROJ-1",
		ExecutionStatus: "success",
		DataScope:       "internal",
	}
}

func TestValidate_OK(t *testing.T) {
	if err := valid().Validate(nil); err != nil {
		t.Fatalf("정상 기록이 거부됨: %v", err)
	}
}

func TestValidate_MissingRequired(t *testing.T) {
	s := valid()
	delete(s, TaskKey)
	err := s.Validate(nil)
	if err == nil || !strings.Contains(err.Error(), TaskKey) {
		t.Fatalf("task_key 누락을 못 잡음: %v", err)
	}
}

func TestValidate_EnumOutOfRange(t *testing.T) {
	s := valid()
	s[ExecutionStatus] = "ok"
	if err := s.Validate(nil); err == nil {
		t.Fatal("허용 밖 실행 상태를 통과시킴")
	}
}

func TestValidate_CustomerDataToExternalModel(t *testing.T) {
	s := valid()
	s[DataScope] = "customer"
	s[ProviderName] = "anthropic"
	if err := s.Validate([]string{"anthropic", "openai"}); err == nil {
		t.Fatal("고객 데이터를 외부 모델로 보낸 기록을 통과시킴")
	}
	s[ProviderName] = "internal"
	if err := s.Validate([]string{"anthropic", "openai"}); err != nil {
		t.Fatalf("사내 모델 기록이 거부됨: %v", err)
	}
}

func TestParseAction(t *testing.T) {
	if _, err := ParseAction(`{"action":"block_ip","target":"203.0.113.10","reason":"rate"}`); err != nil {
		t.Fatalf("정상 제안 거부: %v", err)
	}
	for _, bad := range []string{
		`{"action":"block_ip","target":"203.0.113.10"}`,
		`{"action":"block_ip","target":"x","reason":"y","execute":true}`,
		`not json`,
	} {
		if _, err := ParseAction(bad); err == nil {
			t.Errorf("잘못된 제안을 통과시킴: %s", bad)
		}
	}
}

func TestFindingLabel(t *testing.T) {
	if !SeverityOverrated.Valid() || FindingLabel("maybe").Valid() {
		t.Fatal("판정 라벨 검사가 틀림")
	}
}

func TestValidate_Rules(t *testing.T) {
	ext := []string{"anthropic", "openai"}
	cases := []struct {
		name    string
		mutate  func(Span)
		wantErr string // 비어 있으면 통과해야 함
	}{
		{"접두사 밖 키", func(s Span) { s["user.email"] = "a@b" }, "user.email"},
		{"원문 키", func(s Span) { s["gen_ai.input.messages"] = "hi" }, "gen_ai.input.messages"},
		{"원문 키(구형)", func(s Span) { s["gen_ai.prompt"] = "hi" }, "gen_ai.prompt"},
		{"정수 자리에 문자열", func(s Span) { s[InputTokens] = "12" }, "gen_ai.usage.input_tokens"},
		{"음수 토큰", func(s Span) { s[OutputTokens] = -1 }, "gen_ai.usage.output_tokens"},
		{"정수 int64 허용", func(s Span) { s[InputTokens] = int64(12) }, ""},
		{"비용 int 허용", func(s Span) { s[CostUSD] = 0 }, ""},
		{"비용 음수", func(s Span) { s[CostUSD] = -0.1 }, "bot.cost_usd"},
		{"확신 1 초과", func(s Span) { s[Confidence] = 1.5 }, "bot.confidence"},
		{"확신 경계 1", func(s Span) { s[Confidence] = 1.0 }, ""},
		{"readonly 문자열", func(s Span) { s[ToolReadonly] = "true" }, "bot.tool.readonly"},
		{"도구 결과 열거 밖", func(s Span) { s[ToolResultStatus] = "fine" }, "bot.tool.result_status"},
		{"만료 시각 형식", func(s Span) { s[ApprovalExpiresAt] = "tomorrow" }, "bot.approval_expires_at"},
		{"만료 시각 정상", func(s Span) { s[ApprovalExpiresAt] = "2026-12-23T09:00:00Z" }, ""},
		{"맵 값", func(s Span) { s[Category] = map[string]any{} }, "bot.category"},
		{"nil 값", func(s Span) { s[Category] = nil }, "bot.category"},
		{"알려지지 않은 bot 키 문자열", func(s Span) { s["bot.extra"] = "x" }, ""},
		{"알려지지 않은 bot 키 맵", func(s Span) { s["bot.extra"] = []string{"x"} }, "bot.extra"},
		{"문자열 키에 숫자", func(s Span) { s[BotID] = 7 }, "bot.id"},
		{"제안 ID 정상", func(s Span) { s[ProposalID] = "p-1" }, ""},
		{"제안 ID 경계 128바이트", func(s Span) { s[ProposalID] = strings.Repeat("a", 128) }, ""},
		{"제안 ID 129바이트", func(s Span) { s[ProposalID] = strings.Repeat("a", 129) }, "bot.proposal_id"},
		{"제안 ID 빈 값", func(s Span) { s[ProposalID] = "" }, "bot.proposal_id"},
		{"제안 ID 제어 문자", func(s Span) { s[ProposalID] = "p\n1" }, "bot.proposal_id"},
		{"제안 ID C1 제어 문자", func(s Span) { s[ProposalID] = "p\u00851" }, "bot.proposal_id"},
		{"제안 ID 잘못된 UTF-8", func(s Span) { s[ProposalID] = "p\xff1" }, "bot.proposal_id"},
		{"제안 ID U+FFFD 문자", func(s Span) { s[ProposalID] = "p\ufffd1" }, ""},
		{"제안 ID 숫자", func(s Span) { s[ProposalID] = 1 }, "bot.proposal_id"},
		{"액션 버전 정상", func(s Span) { s[ActionTypeVersion] = "0123456789abcdef" }, ""},
		{"액션 버전 15자", func(s Span) { s[ActionTypeVersion] = "0123456789abcde" }, "bot.action_type_version"},
		{"액션 버전 17자", func(s Span) { s[ActionTypeVersion] = "0123456789abcdef0" }, "bot.action_type_version"},
		{"액션 버전 16진 아님", func(s Span) { s[ActionTypeVersion] = "0123456789abcdeg" }, "bot.action_type_version"},
		{"액션 버전 숫자", func(s Span) { s[ActionTypeVersion] = 1 }, "bot.action_type_version"},
		{"거부 코드", func(s Span) { s[Refusal] = "self_approval" }, ""},
		{"거부 코드 검증 규칙", func(s Span) { s[Refusal] = "validation:public_only" }, ""},
		{"거부 코드 빈 값", func(s Span) { s[Refusal] = "" }, "bot.refusal"},
		{"거부 코드에 오류 문구", func(s Span) { s[Refusal] = "sha mismatch: abc123" }, "bot.refusal"},
		{"거부 코드 뒤에 값", func(s Span) { s[Refusal] = "expired at 12:00" }, "bot.refusal"},
		{"거부 코드 대문자", func(s Span) { s[Refusal] = "SelfApproval" }, "bot.refusal"},
		{"거부 코드 모르는 접두사", func(s Span) { s[Refusal] = "error:boom" }, "bot.refusal"},
		{"거부 코드 검증 id 없음", func(s Span) { s[Refusal] = "validation:" }, "bot.refusal"},
		{"거부 코드 숫자", func(s Span) { s[Refusal] = 3 }, "bot.refusal"},
		{"설정 해시 정상", func(s Span) { s[ConfigHash] = "0123456789abcdef" }, ""},
		{"설정 해시 15자", func(s Span) { s[ConfigHash] = "0123456789abcde" }, "bot.config_hash"},
		{"설정 해시 17자", func(s Span) { s[ConfigHash] = "0123456789abcdef0" }, "bot.config_hash"},
		{"설정 해시 대문자", func(s Span) { s[ConfigHash] = "0123456789ABCDEF" }, "bot.config_hash"},
		{"설정 해시 잘못된 UTF-8", func(s Span) { s[ConfigHash] = "0123456789abcde\xff" }, "bot.config_hash"},
		{"설정 해시 숫자", func(s Span) { s[ConfigHash] = 1 }, "bot.config_hash"},
		{"입력 출처 사람", func(s Span) { s[InputSource] = "human" }, ""},
		{"입력 출처 외부 글", func(s Span) { s[InputSource] = "external_text" }, ""},
		{"입력 출처 다른 봇", func(s Span) { s[InputSource] = "other_bot" }, ""},
		{"입력 출처 목록 밖", func(s Span) { s[InputSource] = "web" }, "bot.input_source"},
		{"입력 출처 잘못된 UTF-8", func(s Span) { s[InputSource] = "human\xff" }, "bot.input_source"},
		{"입력 출처 숫자", func(s Span) { s[InputSource] = 1 }, "bot.input_source"},
		{"검토 시간 0", func(s Span) { s[HumanReviewMs] = 0 }, ""},
		{"검토 시간 int64", func(s Span) { s[HumanReviewMs] = int64(90000) }, ""},
		{"검토 시간 음수", func(s Span) { s[HumanReviewMs] = -1 }, "bot.human_review_ms"},
		{"검토 시간 문자열", func(s Span) { s[HumanReviewMs] = "90000" }, "bot.human_review_ms"},
		{"검토 시간 실수", func(s Span) { s[HumanReviewMs] = 1.5 }, "bot.human_review_ms"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := valid()
			c.mutate(s)
			err := s.Validate(ext)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("통과해야 하는데 거부됨: %v", err)
			case c.wantErr != "" && err == nil:
				t.Fatal("거부해야 하는데 통과됨")
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("오류 문구에 %q 없음: %v", c.wantErr, err)
			}
		})
	}
}

func TestValidate_ErrorOrderStable(t *testing.T) {
	s := valid()
	s["user.email"] = "a@b"
	s["gen_ai.prompt"] = "hi"
	s[InputTokens] = "12"
	s[CostUSD] = -1.0
	first := s.Validate(nil).Error()
	for i := 0; i < 100; i++ {
		if got := s.Validate(nil).Error(); got != first {
			t.Fatalf("오류 순서가 바뀜:\n%s\n%s", first, got)
		}
	}
}

// 목록은 contentKeys를 읽지 않고 따로 적는다. 목록에서 키가 빠지면 실패해야 한다.
func TestValidate_ContentKeys(t *testing.T) {
	for _, k := range []string{
		"gen_ai.input.messages", "gen_ai.output.messages", "gen_ai.system_instructions",
		"gen_ai.tool.definitions", "gen_ai.prompt.variables",
		"gen_ai.tool.call.arguments", "gen_ai.tool.call.result",
		"gen_ai.prompt", "gen_ai.completion",
		"gen_ai.retrieval.documents", "gen_ai.retrieval.query.text",
		"gen_ai.memory.records", "gen_ai.memory.query.text",
	} {
		s := valid()
		s[k] = "원문"
		if err := s.Validate(nil); err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("원문 속성 %s를 통과시킴: %v", k, err)
		}
	}
}
