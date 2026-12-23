# bot-record

여러 봇(리뷰, 배포 확인, 화면 QA, 관측판, 메신저, 위키, 현황판, 가상 고객)이 함께 쓰는 기록 저장소다.

- 목적: 봇이 내린 판정을 머지·되돌림·채택 같은 사람의 결과와 맞춰 다시 채점한다
- 개인 프로젝트로 만들고, 나중에 회사 환경에서 검증한다
- 사내 자료, 사내 주소, 토큰은 넣지 않는다. 회사 쪽 값은 설정으로 받는다

## 원칙

1. 되돌리기 어려운 동작은 사람이 승인한다. 봇은 `{action, target, reason}` 제안만 낸다. 승인은 `bot-approval` 게이트가, 실행은 서명을 검증하는 `bot-guard` 실행기가 한다
2. 모든 실행을 `record/` 스키마로 기록하고, 사람이 확정한 결과로 다시 채점한다
3. 봇 호출 수와 기록 수를 매일 대조한다(`reconcile/`). 불일치는 정상으로 보지 않는다

수집과 확인은 규칙 코드가 하고, 모델은 글과 설명만 쓴다.

## 저장소 나눔

| 저장소 | 담는 것 | 상태 |
|---|---|---|
| `bot-record` (이곳) | 공통 기록 스키마, 일일 대사, 재채점, 전체 계획과 영역 설계 | 생성됨 |
| `bot-approval` | 버튼 뒤 승인 게이트. 승인 규칙과 서명 발급 | 생성됨 |
| `bot-guard` | 승인 서명 검증 실행기, 에이전트 샌드박스 런처, 읽기 전용 도구 프록시(Rust). 쓰기 열쇠는 여기에만 | 생성됨 |
| `review-bot` | 중앙 재사용 워크플로, 지적 분류, 정답 PR 세트, 이해 체크 문제 | 생성됨(1단계) |
| `deploy-check` | 배포 확인 Job, 기대값 저장소, 배포 노트 | 생성됨(2단계) |
| `ui-qa` | Playwright TC, 단언 보호, 가상 고객 실험 폴더 | 생성됨(3단계) |
| `ops-board` | 늘 느린 곳 규칙, 알림 투표, 이슈 후보, 차단 후보 | 생성됨(4·5단계) |
| `work-bot` | 메신저 수신과 규칙 분기, 현황판 | 생성됨(6·8단계) |
| `bot-runtime` | 공용 런타임: 이벤트 관문, 디스패처, 공용 워커, 예산, 게시기, 봇 정의(`bots/`) | 생성 예정 |
| `bot-deploy` | 사내 쿠버네티스·Compose·로컬 배포, Postgres·Temporal 자체 운영 구성 | 생성 예정 |
| `ontology` | 온톨로지 서비스: 객체·링크 정의, 질의·제안·권한 API, 수집기, 액션 유형 | 서비스로 확장 |
| 기존 `llm-wiki`, `software-factory` | 위키·담당 찾기, 구현 | 이어서 사용 |

- 단계별 저장소는 2026-12-22에 모두 만들었다
- 각 저장소의 이슈와 마일스톤이 그 단계의 작업 목록이다
- 영역 설계 원본은 `areas/`에 있다

## 폴더

| 경로 | 내용 | 상태 |
|---|---|---|
| `record/` | 봇 공통 기록: span 속성 키, 레코드 검사, 제안 형식, 판정 라벨 | 코드 |
| `otelrecord/` | `record.Run`을 OTel span 트리로 기록, GenAI·Langfuse 속성 이름 대응, traceparent 전파 | 코드 |
| `cmd/botrecord-emit` | JSON 실행 기록 한 건을 OTLP HTTP/protobuf로 보냄. 송신 오류는 종료 코드 1, 입력·검사 오류는 2 | 코드 |
| `deploy/collector/` | 로컬 확인용 OTel Collector 설정(OTLP HTTP 수신, debug 출력) | 코드 |
| `reconcile/` | 일일 대사: 불일치, 침묵, 등록 안 된 봇, 수집 멈춤 | 코드 |
| `deploy/reconcile/expect.json` | 일일 대사의 운영 기대 봇 목록 | 설정 |
| `langfuse/` | Langfuse Observations API v2 클라이언트(`reconcile-daily -traces langfuse`가 사용) | 코드 |
| `callog/` | 봇이 실행마다 남기는 호출 기록(`<날짜>.jsonl`, UTC 하루 한 파일)과 봇별 trace 수 세기 | 코드 |
| `cmd/reconcile-daily` | 일일 대사 명령. 문제나 수집 오류가 있으면 종료 코드 1, 인자 오류는 2 | 코드 |
| `sfjournal/` | software-factory SQLite 저널을 읽기 전용으로 읽어 `record.Run`으로 바꿈. 대응표는 `docs/sf-journal-mapping.md` | 코드 |
| `cmd/sfjournal-convert` | 저널 변환·검사 명령. 검사 실패가 있으면 종료 코드 1, 옵션·저널 열기·모르는 outcome은 2 | 코드 |
| `baseline/` | 기준선 지표 계산(재시도 소진율, 무수정 머지율, 티켓당 사람 개입). 값과 정의는 `docs/baseline.md` | 코드 |
| `cmd/baseline` | 저널 복사본과 GitHub에서 기준선 표를 출력 | 코드 |
| `schema/bot-record.yaml` | 기록 스키마 원본 | 0단계 |
| `areas/01-review` ~ `areas/09-virtual-users` | 단계별 원문 메모와 [docs/plan.md](docs/plan.md) 연결 | 설계 |
| `docs/` | 단계 계획, 스키마 설명, 지표, 위험, 출처 | 설계 |

## 일일 대사 실행

```sh
go run ./cmd/reconcile-daily -expect expect.json -calls-dir DIR -traces-file FILE [-day YYYY-MM-DD] [-json]
go run ./cmd/reconcile-daily -expect expect.json -calls-dir DIR -traces langfuse [-day YYYY-MM-DD] [-json]
```

- 하루는 UTC `[00:00Z, 다음 날 00:00Z)`. `-day` 기본값은 UTC 기준 어제
- 호출 수는 그날 호출 기록의 서로 다른 `trace_id` 수. 재시도는 같은 trace에 붙는다
- 운영 기대 목록: `deploy/reconcile/expect.json`. 새 봇은 여기에 등록한다. 호출형 봇의 `min_runs`는 0
- 예시 입력: `cmd/reconcile-daily/testdata/`
- `-traces langfuse`
  - 환경 변수 `LANGFUSE_BASE_URL`, `LANGFUSE_PUBLIC_KEY`, `LANGFUSE_SECRET_KEY`로 Observations API v2를 읽는다
  - 루트 observation의 `traceName`별 서로 다른 `traceId` 수를 센다
  - `-traces-file`과 함께 쓸 수 없다(종료 코드 2)
  - 평문 http는 루프백 주소에만 허용한다
- 페이지가 50개를 넘으면 잘린 수로 대사하지 않고 오류로 끝낸다
- 429는 `Retry-After`만큼 한 번 기다린 뒤 다시 시도한다

## 로컬 Collector 확인

```sh
docker run --rm -p 127.0.0.1:4318:4318 \
  -v "$PWD/deploy/collector/config.yaml:/etc/otelcol/config.yaml:ro" \
  otel/opentelemetry-collector:0.167.0 --config=/etc/otelcol/config.yaml
go run ./cmd/botrecord-emit -endpoint http://127.0.0.1:4318/v1/traces -service bot-record-dev < cmd/botrecord-emit/testdata/run.json
# Collector 출력에서 bot.id, gen_ai.operation.name, execute_tool 자식 span 확인
```

- 엔드포인트는 경로까지 적는다. 평문 `http`는 루프백 주소에만 허용한다.
- 인증 헤더는 명령줄 인자로 받지 않고 `OTEL_EXPORTER_OTLP_TRACES_HEADERS`로 넘긴다.
- `otlptracehttp`는 송신 실패(4xx·연결 거부)를 `Shutdown` 반환값으로 알리지 않고 전역 오류 처리기로만 보고한다
- `botrecord-emit`은 처리기로 오류를 모아 종료 코드 1로 낸다
- 이 패키지를 직접 쓰는 쪽도 `otel.SetErrorHandler`를 걸어야 실패를 알 수 있다
- `NewProvider`는 모든 span을 기록하고, 배치 대기열이 차면 `Emit`이 자리가 날 때까지 기다린다
- 이 대기의 상한은 `Options.Timeout`(기본 15초)이다. 넘기면 `Emit`이 `ErrEmitTimeout`을 돌려주고 남은 span은 끝내지 않는다. `botrecord-emit`은 종료 코드 1로 낸다

## 검증

```sh
gofmt -l .
go vet ./...
golangci-lint run
go test -race ./...
```

## 확인한 것과 못 한 것

### 확인한 것

- `record/`, `reconcile/` 단위 테스트와 `go vet`. 검사를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- `callog/`, `cmd/reconcile-daily` 단위 테스트. 가드(trace 중복 제거, 파일 없음·다른 날·깨진 줄 오류, nil을 빈 맵으로, 수집 실패 시 nil 전달, 종료 코드 1)를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- `sfjournal/`, `cmd/sfjournal-convert` 단위 테스트. 가드(읽기 전용, 경로 `?`·`#` 거부, 열·표 없음, 모르는 outcome 멈춤, 끝나지 않은 실행 제외, timeout 대응, 검사 실패 기록, 옵션 검사, 종료 코드 1)를 하나씩 빼면 테스트가 실패하는지도 확인했다. 실제 저널 세 개 복사본 변환 결과는 `docs/sf-journal-mapping.md`.
- `baseline/`, `cmd/baseline` 단위 테스트(GitHub는 가짜 서버). 가드(소진 원인 다섯, interrupted·미종료 제외, 마지막 published 선택, same·changed 분모, 빈 값 제외, 병합·닫힘 일감, 표본 없음 표기, 봇·PENDING 제외, 로그인 없는 커밋 이름 판정, 쪽 넘기기, HTTP 오류, 조회 실패 제외)를 하나씩 빼면 테스트가 실패하는지도 확인했다. 실제 저널 복사본 측정 결과는 `docs/baseline.md`.
- `langfuse/`, `reconcile/langfuse.go`, `cmd/reconcile-daily` 단위 테스트(httptest 녹화 응답). 가드(traceId 중복 제거, 끝 시각 이상 제외, 빈 페이지의 커서, 페이지 상한, 429 한 번만 재시도, 비 2xx 오류, 요청 쿼리, 인증, 평문 원격 http·키 없음 거부, `-traces-file` 동시 사용·환경 변수 없음 종료 코드 2)를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- 로컬 Langfuse에 `botrecord-emit`으로 하루 3건을 넣고 호출 기록과 대사해 일치(종료 코드 0), 호출 기록에만 1줄을 더 넣어 `mismatch calls=4 traces=3`(종료 코드 1)을 봤다. 같은 요청이 한 번 422(`Request timed out`)를 받고 다음에 200이 된 적이 있다. 이 경우 수집 실패로 보고 종료 코드 1이며 자동 재시도는 하지 않는다.
- `otelrecord/export.go`, `cmd/botrecord-emit` 단위 테스트(httptest가 protobuf 본문·헤더 수신, 400 보고, 종료 코드). 가드(스킴, 경로, 평문 원격, ServiceName, 헤더, 오류 처리기, traceparent)를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- 로컬 Collector 0.167.0(Docker)에 span 3건 송신, debug 출력에서 `bot.id`, `gen_ai.operation.name`, `execute_tool read_file` 자식 span 확인. 로컬 Langfuse에도 송신해 v2 observations로 AGENT·TOOL·GENERATION 3건과 부모 관계를 다시 읽었다. 잘못된 인증은 401로 종료 코드 1, Collector가 없으면 약 10초 뒤 종료 코드 1.
- `NewProvider`의 전송 보장(sampled 플래그 `00` 부모, `OTEL_TRACES_SAMPLER=always_off`, 대기열 4에 span 1001개, 속성 개수·길이 제한 환경 변수)과 수신한 protobuf의 이름·값·부모, 원문 키 13개 거부, 규약 이름을 두 파일에만 두는 검사, `botrecord-emit`의 `Shutdown` 시간 초과와 오류 처리기 복원 테스트. 가드를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- 로컬 Collector 0.167.0에 `botrecord-emit`을 두 번(둘째는 sampled 플래그 `00`인 `-traceparent`) 실행해 span 6개 수신, 그중 3개가 넘긴 trace ID인 것을 확인.
- `bot.config_hash`·`bot.input_source`·`bot.human_review_ms` 검사, 교정 판정(`CorrectedWithin`), 평균·중앙값·최댓값 출력의 단위 테스트(고정 데이터).
- 응답 없는 수신기에 span 3000개를 보낼 때 `Emit`의 상한, 상한 뒤 남은 span을 끝내지 않는 것, `botrecord-emit` 종료 코드 1, 숫자가 든 규약 이름 검사의 단위 테스트.
- 30일·90일 창 경계와 `DecodeRun`의 잘못된 UTF-8·짝 없는 서로게이트 거부. 창 길이를 바꾸거나 거부를 빼면 테스트가 실패하는지도 확인했다.

### 못 한 것

- 30일·90일 되돌림·후속 수정 수집과 score를 남기는 재채점 작업, 실행 기록에 설정 해시를 채우는 코드(판정 함수만 있음). 호출처와 해시 계산 방법은 [설계](docs/design/correction-and-config-hash.md).
- 그날 호출 기록 파일이 없으면 수집 실패로 보므로, 호출형 봇(`min_runs: 0`)만 있어 아무 일도 없는 날에도 실패가 난다. 운영 뒤 거짓 경보가 잦으면 다시 정한다.
- 저널이 WAL 모드로 쓰이는 중일 때의 읽기 전용 열기(복사본으로만 확인), 저널 자동 복사.
- 예약 실행·알림, 봇 쪽 `callog.Append` 연동, 회사 Langfuse 대사(#2 결정 뒤), 자체 운영 v3 지원.
- 원격 https 서버 송신, 재전송 대기열.
- 회사 Langfuse 연결(인증 값은 #2 결정 뒤), 재채점 작업, 1~9단계 구현.
