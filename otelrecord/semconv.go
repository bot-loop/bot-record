package otelrecord

// SemconvGenAI는 따르는 GenAI 규약 판이다. 바꾸면 이 파일의 표와 semconv_test.go를 함께 고친다.
const SemconvGenAI = "semantic-conventions-genai v0.1.0"

const (
	attrOperationName = "gen_ai.operation.name"
	attrAgentName     = "gen_ai.agent.name"
	attrAgentVersion  = "gen_ai.agent.version"
	attrToolName      = "gen_ai.tool.name"
	attrErrorType     = "error.type"

	opInvokeAgent = "invoke_agent"
	opChat        = "chat"
	opExecuteTool = "execute_tool"

	lfTraceName       = "langfuse.trace.name"
	lfObservationType = "langfuse.observation.type"

	lfAgent      = "agent"
	lfTool       = "tool"
	lfGeneration = "generation"
	lfSpan       = "span"
)

// renamed는 record 키 → OTel 키 대응이다. 표에 없는 키는 이름 그대로 보낸다.
// v0.1.0에서는 record의 gen_ai.* 키가 규약 이름과 같아 비어 있다.
var renamed = map[string]string{}

func otelKey(recordKey string) string {
	if k, ok := renamed[recordKey]; ok {
		return k
	}
	return recordKey
}
