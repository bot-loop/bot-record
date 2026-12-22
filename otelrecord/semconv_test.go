package otelrecord

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/attribute"
)

// 규약 판을 올릴 때 이 테스트를 고치게 해 갱신을 리뷰에서 드러낸다.
func TestSemconvPinned(t *testing.T) {
	if SemconvGenAI != "semantic-conventions-genai v0.1.0" {
		t.Errorf("SemconvGenAI = %q", SemconvGenAI)
	}
	if len(renamed) != 0 {
		t.Errorf("v0.1.0에서는 이름 대응 표가 비어 있어야 함: %v", renamed)
	}
	if got := otelKey("gen_ai.request.model"); got != "gen_ai.request.model" {
		t.Errorf("otelKey = %q", got)
	}
}

// renamed를 바꾸므로 t.Parallel()을 쓰지 않는다.
func TestRenamedApplied(t *testing.T) {
	renamed["bot.task_key"] = "bot.task"
	t.Cleanup(func() { delete(renamed, "bot.task_key") })

	sr, tr := newTracer()
	mustEmit(t, context.Background(), tr, validRun())
	root := byName(t, sr, "invoke_agent review-bot")
	wantAttr(t, root, "bot.task", attribute.StringValue("PROJ-1"))
	noAttr(t, root, "bot.task_key")
}
