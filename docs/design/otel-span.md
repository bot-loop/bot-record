# OTel span 변환 계층 계약

- 대상 이슈: bot-loop/bot-record#1. 이 문서가 다루는 이슈는 #1 하나
- 하위 이슈 #18(타입과 검사), #19(변환), #20(내보내기)의 코드는 main에 있음. 이 문서는 그 계약을 적고 #1을 닫기 전에 채울 빈틈을 정함
- 기준 코드: `ceef909`

## 공통

### 함께 쓰는 타입

| 타입 | 위치 | 쓰임 |
|---|---|---|
| `record.Span` | `record/record.go` | 속성 맵. 키는 `bot.` 또는 `gen_ai.` 접두사 |
| `record.Run`, `record.Step` | `record/run.go` | 실행 한 번과 그 단계. 변환의 입력 |
| `otelrecord.Options` | `otelrecord/emit.go` | 외부 모델 제공자 목록 |
| `otelrecord.ExportConfig` | `otelrecord/export.go` | OTLP HTTP 설정 |

- 위 타입의 필드와 `record`의 속성 이름은 이번 작업에서 그대로 둠
- 의존 방향: `otelrecord` → `record`. `record`는 표준 라이브러리만 씀

### 고정한 판

| 대상 | 판 | 상태 | 출처 |
|---|---|---|---|
| OTel GenAI 규약 | `semantic-conventions-genai` v0.1.0(2026-11-21) | Development(실험) | https://github.com/open-telemetry/semantic-conventions-genai/tree/v0.1.0/docs/gen-ai |
| OTel Go SDK, `otlptracehttp` | v1.48.0 | `go.mod`에 고정 | https://github.com/open-telemetry/opentelemetry-go/tree/v1.48.0 |
| OTLP protobuf Go 타입 | `go.opentelemetry.io/proto/otlp` v1.11.0 | 테스트에서만 import | https://github.com/open-telemetry/opentelemetry-proto-go |
| OTel Collector | `otel/opentelemetry-collector:0.167.0` | 로컬 확인용 이미지 | https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.167.0 |

- 2026-12-22에 v0.1.0이 유일한 릴리스임을 확인. `gen_ai.*` 속성은 모두 Development, 함께 쓰는 `error.type`은 Stable
- v0.1.0 뒤의 main에는 호환이 깨지는 변경이 쌓여 있음(https://github.com/open-telemetry/semantic-conventions-genai/tree/main/changelog.d). 이번에는 v0.1.0에 머묾

### 구현 순서

1. `record`의 원문 키 추가
2. `NewProvider` 설정과 수신기 테스트
3. `botrecord-emit` 오류 처리
4. 문서와 스키마 주석, 로컬 Collector 확인

이슈가 하나이므로 PR도 하나로 냄

## #1 OTel span 변환 계층

### 목표

- `record.Run` 한 건을 OTel span 트리로 바꾸고 OTLP HTTP/protobuf로 보냄
- 규약 이름 대응은 `otelrecord/semconv.go`에만 둠
- 보낸 기록이 빠지면 오류로 드러나거나 처음부터 빠지지 않음

### 이미 있는 것과 채울 것

| 이슈의 요구 | 상태 |
|---|---|
| 변환 함수, 도구 호출의 자식 span | 있음. `otelrecord.Emit` |
| exporter를 HTTP로 고정 | 있음. `otelrecord.NewProvider` |
| 변환 단위 테스트 | 있음. `otelrecord/emit_test.go` |
| `gen_ai.*` 이름은 한곳에서만 | 코드는 지킴. 어기면 실패하는 테스트가 없음(빈틈 5) |
| Collector 디버그 출력에서 속성 확인 | README에 결과만 있고 출력이 이슈·PR에 첨부되지 않음. 구현 PR에 첨부 |

기준 코드에서 재현한 빈틈은 다음과 같음

| 번호 | 빈틈 | 재현 결과 |
|---|---|---|
| 1 | 부모 `traceparent`의 sampled 플래그가 `00`이거나 `OTEL_TRACES_SAMPLER=always_off`면 전송이 없음 | 3개 중 0개 수신. 오류 없음, `botrecord-emit`은 trace ID를 찍고 종료 코드 0 |
| 2 | 배치 대기열(기본 2048)이 차면 span을 버림 | 20,001개 중 6,144개 수신. 오류 없음 |
| 3 | 속성이 128개를 넘거나 `OTEL_SPAN_ATTRIBUTE_*` 제한이 걸리면 속성을 버리거나 값을 자름 | 212개 중 84개 버림. 오류 없음 |
| 4 | v0.1.0의 검색·기억 원문 키 네 개가 `record` 검사를 통과 | `gen_ai.retrieval.query.text`에 넣은 원문이 통과 |
| 5 | 규약 이름을 다른 파일에 적어도 드러나지 않음 | 해당 테스트 없음 |
| 6 | `otel.SetErrorHandler(nil)` 뒤에 `otel.Handle`이 불리면 nil 역참조로 패닉 | `botrecord-emit`이 끝날 때 nil을 넣음. `Shutdown` 시간 초과 뒤 남은 전송 고루틴이 오류를 내면 걸림 |
| 7 | 가짜 수신기 테스트가 본문 길이만 봄 | protobuf 안의 이름과 값이 틀려도 통과 |

- 빈틈 1의 원인: SDK 기본 샘플러가 `ParentBased(AlwaysSample)`이고 환경 변수가 이를 바꿈(https://github.com/open-telemetry/opentelemetry-go/blob/v1.48.0/sdk/trace/provider.go)
- 빈틈 2의 원인: 대기열이 차면 버리는 것이 배치 처리기의 기본 동작(https://github.com/open-telemetry/opentelemetry-go/blob/v1.48.0/sdk/trace/batch_span_processor.go)
- 빈틈 3의 원인: span 제한의 기본값과 환경 변수(https://github.com/open-telemetry/opentelemetry-go/blob/v1.48.0/sdk/trace/span_limits.go)

### 범위 밖

- `record`의 속성 이름 변경, 규약 v0.1.0 뒤의 판으로 올리기
- 배치나 재전송용 디스크 대기열, 메트릭과 로그 신호
- `otelrecord.Emit`에 다른 TracerProvider의 tracer를 넘기는 쪽의 샘플러 설정. 그 저장소가 정함
- 회사 Langfuse 연결과 인증 값

### 공개 인터페이스

시그니처는 지금 그대로 유지함

```go
package otelrecord

const SemconvGenAI = "semantic-conventions-genai v0.1.0"

type Options struct {
	ExternalProviders []string
	Timeout           time.Duration // span 기록 대기 상한. 0 이하면 DefaultEmitTimeout(15초)
}

func Emit(ctx context.Context, tr trace.Tracer, r record.Run, opt Options) (trace.SpanContext, error)

type ExportConfig struct {
	EndpointURL    string
	Headers        map[string]string
	ServiceName    string
	ServiceVersion string
	Timeout        time.Duration
}

func NewProvider(ctx context.Context, c ExportConfig) (*sdktrace.TracerProvider, error)

func ContextWithTraceParent(ctx context.Context, traceparent string) (context.Context, error)
func TraceParent(sc trace.SpanContext) string
```

```sh
botrecord-emit -endpoint URL -service NAME [-traceparent TP] [-external a,b] < run.json
```

### span 형식

| 대상 | 조건 | 이름 | 종류 | 변환이 더하는 속성 |
|---|---|---|---|---|
| 루트 | `gen_ai.provider.name` 있음 | `invoke_agent <bot.id>` | Client | `gen_ai.operation.name`, `gen_ai.agent.name`, `gen_ai.agent.version`, `langfuse.observation.type=agent` |
| 루트 | 없음 | `bot.run <bot.id>` | Internal | `langfuse.observation.type=agent` |
| 도구 단계 | `bot.tool.name` 있음 | `execute_tool <도구>` | Internal | `gen_ai.operation.name`, `gen_ai.tool.name`, `bot.step.name`, `langfuse.observation.type=tool` |
| 모델 단계 | 도구가 아니고 `gen_ai.request.model` 있음 | `chat <모델>` | Client | `gen_ai.operation.name`, `bot.step.name`, `langfuse.observation.type=generation` |
| 그 밖의 단계 | 나머지 | 단계 이름 | Internal | `langfuse.observation.type=span` |

- `record`의 속성은 `renamed` 표를 거쳐 모두 실음. v0.1.0에서는 이름이 같아 표가 비어 있음
- 값 타입: 문자열, 참거짓, 정수, 실수. 그 밖은 오류
- 부모가 없는 루트에만 `langfuse.trace.name`을 넣음
- 루트의 `failure`와 `timeout`, 도구 단계의 `error`는 상태 Error와 `error.type`을 남김. `undecidable`과 `empty`는 상태를 두지 않음
- 시작과 끝 시각은 입력 값 그대로 씀
- 같은 키가 입력과 변환 양쪽에 있으면 변환이 넣은 값이 남음
- Langfuse는 `langfuse.observation.type`을 항상 먼저 보고 OTLP는 HTTP/JSON과 HTTP/protobuf만 받음. gRPC는 지원하지 않음(https://langfuse.com/integrations/native/opentelemetry)

규약과 다른 점 하나는 그대로 둠

- v0.1.0은 원격 에이전트 호출을 Client, 같은 프로세스 안의 호출을 Internal로 나눔(https://github.com/open-telemetry/semantic-conventions-genai/blob/v0.1.0/docs/gen-ai/gen-ai-agent-spans.md)
- 루트의 Client는 #19에서 정한 계약이고 `bot-approval`이 이미 `Emit`을 씀. 규약 판을 올리는 작업에서 함께 다시 정함

### 바꿀 동작

#### `NewProvider`: 받은 span을 모두 내보냄

`otelrecord/export.go`의 반환부를 다음으로 바꿈

```go
limits := sdktrace.NewSpanLimits()
limits.AttributeCountLimit = -1
limits.AttributeValueLengthLimit = -1
return sdktrace.NewTracerProvider(
	sdktrace.WithBatcher(exp, sdktrace.WithBlocking()),
	sdktrace.WithSampler(sdktrace.AlwaysSample()),
	sdktrace.WithRawSpanLimits(limits),
	sdktrace.WithResource(res),
), nil
```

- `AlwaysSample`: 모든 실행을 기록하고 매일 호출 수와 대조하는 README 원칙 2와 3에 맞춤. 코드로 준 샘플러는 `OTEL_TRACES_SAMPLER`보다 우선함
- W3C는 기록 여부를 정하는 쪽이 sampled 플래그를 따르기를 권함(SHOULD, https://www.w3.org/TR/trace-context/#sampled-flag). 봇 기록은 빠지면 대사에서 불일치가 되므로 이 권고를 따르지 않음. trace ID와 부모 ID는 그대로 이어받음
- `WithBlocking`: 대기열이 차면 `Emit`이 자리가 날 때까지 기다림. 함수 주석에 이 대기를 적음
- 대기의 대가: 수신기가 죽어 있고 span이 2048개를 넘으면 `Emit`이 길어짐. 5,001개를 닫힌 포트로 보낸 측정에서 175초 뒤 송신 실패로 끝남. 정상 수신기에서는 20,001개의 `Emit`이 0.2초(2026-12-22, 개발 노트북에서 한 번 측정)
- 요청 하나의 상한은 `ExportConfig.Timeout`(기본 10초)
- `Emit` 전체의 상한은 `Options.Timeout`(기본 15초, #33). 넘기면 `ErrEmitTimeout`을 돌려주고 막혀 있던 span 뒤의 단계와 루트는 끝내지 않음. 위 175초 측정은 상한을 두기 전 값
- `bot-record`를 의존하는 저장소 다섯(`bot-approval`, `review-bot`, `deploy-check`, `ops-board`, `work-bot`)의 main에서 `NewProvider`를 부르는 코드는 없고 지금은 `botrecord-emit`만 씀. 봇 프로세스에서 쓰게 되면 `Timeout`을 줄이거나 `Emit`을 따로 돌림

#### `record`: 원문 키 네 개 추가

`contentKeys`에 다음을 더함

- `gen_ai.retrieval.documents`, `gen_ai.retrieval.query.text`
- `gen_ai.memory.records`, `gen_ai.memory.query.text`

고른 기준은 실행 중에 오간 글이나 저장된 데이터가 그대로 들어가는 속성임(https://github.com/open-telemetry/semantic-conventions-genai/blob/v0.1.0/docs/registry/attributes/gen-ai.md). `gen_ai.*_ref`는 저장 위치만 담아 거부하지 않음. `gen_ai.tool.description`과 `gen_ai.skill.*`는 작성자가 쓴 정의라 이번 목록에서 뺌

#### `botrecord-emit`: 오류 처리기와 대기 상한

- `run`의 시그니처를 `run(ctx, args, timeout, stdin, stdout, stderr)`로 바꿈. `main`은 상수 `sendTimeout = 15 * time.Second`를 넘기고 `Emit`과 `Shutdown`에 각각 상한으로 씀(#33)
- 끝날 때 nil을 넣는 대신 `otel.GetErrorHandler()`로 받아 둔 이전 처리기를 되돌림
- `otelrecord`의 기존 테스트에 있는 `otel.SetErrorHandler(nil)`도 같은 방식으로 고침

### 오류와 실패 때 동작

| 상황 | `otelrecord` | `botrecord-emit` 종료 코드 |
|---|---|---|
| 검사 실패(필수 속성, 원문 키, 시각, 고객 데이터와 외부 모델) | `Emit`이 오류를 돌려주고 span을 시작하지 않음 | 2 |
| 깨진 JSON, 옵션 누락 | 해당 없음 | 2 |
| 깨진 `traceparent` | `ContextWithTraceParent`가 오류. 새 trace를 만들지 않음 | 2 |
| 서비스 이름 없음, 경로 없는 주소, 루프백 밖 평문 http | `NewProvider`가 오류 | 2 |
| 4xx 응답, 연결 거부 | 전역 오류 처리기로 보고 | 1 |
| 수신기가 일부 거부(`partial_success`) | 전역 오류 처리기로 보고 | 1 |
| `Shutdown` 시간 초과 | `Shutdown`이 `context.DeadlineExceeded`를 돌려줌 | 1 |
| 대기열에 막혀 `Emit` 상한 초과 | `Emit`이 `ErrEmitTimeout` | 1 |
| 정상 | 루트의 `SpanContext` | 0, `trace_id=… span_id=…` 출력 |

- 종료 코드가 0이 아니면 stdout에 아무것도 쓰지 않음
- `otlptracehttp`의 전송 오류는 `Shutdown` 반환값에 없음. `NewProvider`를 쓰는 쪽이 `otel.SetErrorHandler`를 걸어야 함
- 일부 거부의 규격: https://opentelemetry.io/docs/specs/otlp/#partial-success-1

### 파일별 변경 목록

| 파일 | 변경 |
|---|---|
| `record/record.go` | `contentKeys`에 원문 키 네 개 추가 |
| `record/record_test.go` | `TestValidate_ContentKeys` |
| `otelrecord/export.go` | 샘플러, 대기, 제한 설정과 함수 주석 |
| `otelrecord/export_test.go` | protobuf를 해석하는 가짜 수신기, 아래 표의 `TestNewProvider_*`, 처리기 되돌리기 |
| `otelrecord/semconv_test.go` | `TestSemconvNamesInOneFile` |
| `cmd/botrecord-emit/main.go` | 대기 상한 인자, 이전 처리기 되돌리기 |
| `cmd/botrecord-emit/main_test.go` | 호출부 수정, `TestRun_ShutdownTimeout`, `TestRun_RestoresErrorHandler` |
| `go.mod` | `go.opentelemetry.io/proto/otlp` v1.11.0과 `google.golang.org/protobuf` v1.36.12를 직접 의존으로 옮김. `go mod tidy` 결과이며 `go.sum`은 그대로 |
| `schema/bot-record.yaml` | 머리 주석의 「`record/` 변환 계층」을 `otelrecord/semconv.go`로 고침. `bot.step.name`을 `tool_child_span` 아래에 추가 |
| `docs/schema.md` | `bot.step.name` 행 추가: 도구·모델 단계의 이름, 변환이 넣음 |
| `README.md` | 「확인한 것」에 새 테스트와 Collector 확인을 적고 「못 한 것」에서 `Shutdown` 시간 초과 항목을 지움 |

### 테스트에 쓰는 가짜 수신기

- `httptest` 서버가 `Content-Encoding: gzip`을 풀고 본문을 `ExportTraceServiceRequest`로 해석해 span을 모음
- 해석에 실패하면 테스트를 실패시키고 400을 돌려줌
- 응답은 200과 `Content-Type: application/x-protobuf`. 일부 거부 시험은 `ExportTraceServiceResponse`의 `PartialSuccess`를 채워 돌려줌
- 전역 오류 처리기나 환경 변수를 바꾸는 테스트에는 `t.Parallel()`을 쓰지 않음

### 안전장치와 테스트

새로 넣는 것

| 안전장치 | 빼면 실패해야 하는 테스트 | 테스트가 보는 것 |
|---|---|---|
| `WithSampler(AlwaysSample())` | `TestNewProvider_RecordsUnsampledParent`, `TestNewProvider_IgnoresSamplerEnv` | 플래그 `00`인 부모와 `always_off`에서 3개 수신 |
| `WithBlocking()` | `TestNewProvider_KeepsAllSpans` | `OTEL_BSP_MAX_QUEUE_SIZE=4`, 단계 1000개에서 1001개 수신 |
| `AttributeCountLimit = -1` | `TestNewProvider_KeepsAllAttributes` | 개수 제한 환경 변수 3에서 추가 속성 200개 수신, 버린 수 0 |
| `AttributeValueLengthLimit = -1` | `TestNewProvider_KeepsAllAttributes` | 길이 제한 환경 변수 4에서 10자 값이 그대로 |
| 원문 키 네 개 거부 | `TestValidate_ContentKeys` | `contentKeys` 13개를 하나씩 넣어 모두 거부 |
| 규약 이름을 한 파일에만 둠 | `TestSemconvNamesInOneFile` | 테스트가 아닌 Go 파일의 문자열 상수를 구문 분석. `^(gen_ai\|langfuse)\.[a-z_.]+$`와 맞는 값은 `otelrecord/semconv.go`와 `record/record.go`에만 허용하고 두 파일에서 하나 이상 찾아야 함 |
| 전송 본문의 이름·값·부모 | `TestNewProvider_WireAttributes` | 받은 protobuf의 `bot.id`, `gen_ai.operation.name`, `bot.tool.readonly`, `gen_ai.usage.input_tokens`, 부모 ID |
| `Shutdown` 오류를 종료 코드에 합침 | `TestRun_ShutdownTimeout` | 503만 내는 서버와 상한 200ms에서 종료 코드 1, stdout 비어 있음 |
| 이전 오류 처리기 되돌리기 | `TestRun_RestoresErrorHandler` | `run`이 끝난 뒤 `otel.Handle`로 넣은 오류를 이전 처리기가 받음 |

`TestNewProvider_PartialSuccessSurfaces`는 안전장치가 라이브러리 안에 있어 뺄 코드가 없음. 라이브러리 판을 올릴 때 동작이 바뀌는지 보는 용도임

이미 있는 것. 구현 뒤에도 그대로 통과해야 함

| 안전장치 | 빼면 실패하는 테스트 |
|---|---|
| `Emit` 시작 전 검사 | `TestEmit_InvalidEmitsNothing` |
| `failure`·`timeout`·도구 `error`의 상태 | `TestEmit_Status` |
| 부모가 있으면 `langfuse.trace.name` 생략 | `TestEmit_AttachedToRemoteParent` |
| 깨진 `traceparent` 거부 | `TestContextWithTraceParent` |
| 이름 대응 표 적용 | `TestRenamedApplied` |
| 규약 판 고정 | `TestSemconvPinned` |
| 주소 스킴·경로·평문 제한 | `TestCheckEndpoint` |
| 서비스 이름 필수 | `TestNewProvider_Rejects` |
| 헤더 전달 | `TestNewProvider_SendsProtobuf` |
| 전송 오류를 종료 코드에 합침 | `TestRun` |

- 확인 방법: 안전장치 코드를 한 곳씩 빼고 `go test ./otelrecord ./record ./cmd/botrecord-emit`을 돌려 표의 테스트가 실패하는지 봄. 결과를 PR 「검증」에 적음
- 설계 때 사본에 시험 구현을 넣어 실행함. 새 테스트가 모두 통과했고 코드가 있는 안전장치는 하나씩 뺐을 때 표의 테스트가 실패함

### 검증 명령

```sh
test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run ./...
go test -race ./...
go mod tidy && git diff --exit-code go.mod go.sum
go test -count=1 -run 'TestNewProvider_|TestSemconv' ./otelrecord
go test -count=1 -run 'TestValidate_ContentKeys' ./record
go test -count=1 -run 'TestRun' ./cmd/botrecord-emit
```

- 기대 결과: 모두 종료 코드 0, 건너뛴 테스트 없음. `go mod tidy` 줄은 커밋한 뒤 실행

로컬 Collector 확인. 호스트 포트는 Docker가 빈 번호로 고름

```sh
docker run -d --name bot-record-col -p 127.0.0.1::4318 \
  -v "$PWD/deploy/collector/config.yaml:/etc/otelcol/config.yaml:ro" \
  otel/opentelemetry-collector:0.167.0 --config=/etc/otelcol/config.yaml
sleep 3
addr=$(docker port bot-record-col 4318 | head -1)
go run ./cmd/botrecord-emit -endpoint "http://$addr/v1/traces" -service bot-record-dev \
  < cmd/botrecord-emit/testdata/run.json
go run ./cmd/botrecord-emit -endpoint "http://$addr/v1/traces" -service bot-record-dev \
  -traceparent 00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00 \
  < cmd/botrecord-emit/testdata/run.json
sleep 2
docker logs bot-record-col 2>&1 | grep -E 'Trace ID|Parent ID|Name  |Kind  |-> (bot|gen_ai|langfuse)\.'
docker rm -f bot-record-col
```

- 기대 결과: 두 명령 모두 종료 코드 0. 출력에 span 6개, 그중 3개의 Trace ID가 `0af7651916cd43dd8448eb211c80319c`
- 기준 코드에서는 둘째 명령도 종료 코드 0이지만 Collector가 받은 span은 3개뿐임(빈틈 1)
- 이 출력을 PR에 첨부하면 이슈 댓글의 「로컬 Collector debug 출력 확인」 조건이 채워짐

### 이슈를 닫는 조건

- 하위 이슈 #18, #19, #20은 닫혀 있음
- 구현 PR이 위 검증을 통과하고 Collector 출력을 첨부하면 `Closes #1`로 엶
- Docker를 쓸 수 없어 출력을 첨부하지 못하면 `Refs #1`로 열고 남은 것을 적음

### 확인 못 하는 것과 남은 것

- 회사 Langfuse 실연결. 인증 값과 접속 주소가 있어야 함. 이 문서의 테스트는 가짜 수신기와 로컬 Collector까지 봄
- 원격 https 서버로의 전송. 인증서와 외부 서버가 필요함
- Langfuse 문서가 v4의 실시간 표시용으로 안내하는 `x-langfuse-ingestion-version: 4` 헤더의 효과[미확인]. 필요하면 `OTEL_EXPORTER_OTLP_TRACES_HEADERS`로 넘기며 코드는 바꾸지 않음
- 소비 저장소는 `bot-record` v0.1.1 태그를 씀. 이번 변경은 새 태그를 내고 각 저장소가 판을 올려야 반영됨. 태그 발행은 이 이슈 밖
- `bot-approval`은 자기 tracer를 `Emit`에 넘김. 그 TracerProvider의 샘플러와 대기열에는 `NewProvider`의 설정이 적용되지 않음
