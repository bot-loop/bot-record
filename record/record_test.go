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
