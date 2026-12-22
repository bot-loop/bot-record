package reconcile

import (
	"context"

	"github.com/bot-loop/bot-record/langfuse"
)

// LangfuseTraces는 Langfuse에 들어간 루트 trace 수를 TraceCounter로 쓴다.
// trace 이름(langfuse.trace.name)이 봇 이름이다.
type LangfuseTraces struct {
	Client   *langfuse.Client
	MaxPages int // 0이면 langfuse.DefaultMaxPages
}

// CountTraces는 그날 [Start, End)에 시작한 루트의 서로 다른 trace 수를 이름별로 돌려준다.
func (l LangfuseTraces) CountTraces(ctx context.Context, d Day) (map[string]int, error) {
	c := *l.Client
	if l.MaxPages > 0 {
		c.MaxPages = l.MaxPages
	}
	return c.RootTraceCounts(ctx, d.Start, d.End)
}
