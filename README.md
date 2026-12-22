# bot-record

여러 봇(리뷰, 배포 확인, 화면 QA, 관측판, 메신저, 위키, 현황판, 가상 고객)이 함께 쓰는 기록 바닥입니다. 봇이 내린 판정을 머지·되돌림·채택 같은 사람의 결과와 맞춰 다시 채점하는 것이 목적입니다.

개인 프로젝트로 만들고, 나중에 회사 환경에서 검증합니다. 그래서 사내 자료, 사내 주소, 토큰은 넣지 않고, 회사 쪽 값은 설정으로 받습니다.

## 원칙 셋

1. 되돌리기 어려운 한 번은 사람이 누른다. 봇은 `{action, target, reason}` 제안만 내고, 실행은 `bot-approval` 저장소의 게이트가 한다.
2. 봇도 틀린다. 그래서 모든 실행을 `record/` 스키마로 남기고, 사람이 확정한 결과로 다시 채점한다.
3. 조용하면 먼저 의심한다. 봇 호출 수와 기록 수를 매일 맞춰 보고(`reconcile/`), 맞지 않으면 정상으로 보지 않는다.

모으고 확인하는 일은 규칙 코드가 하고, 모델은 글과 설명만 쓴다.

## 저장소 나눔

| 저장소 | 담는 것 | 만드는 때 |
|---|---|---|
| `bot-record` (이곳) | 공통 기록 스키마, 일일 대사, 재채점, 전체 계획과 영역 설계 | 0단계 |
| `bot-approval` | 버튼 뒤 승인 게이트와 행동 핸들러. 쓰기 열쇠는 여기에만 | 0단계 |
| `review-bot` | 중앙 재사용 워크플로, 지적 분류, 정답 PR 세트, 이해 체크 문제 | 1단계 시작 때 |
| `deploy-check` | 배포 확인 Job, 기대값 저장소, 배포 노트 | 2단계 |
| `ui-qa` | Playwright TC, 단언 보호, 가상 고객 실험 폴더 | 3단계 |
| `ops-board` | 늘 느린 곳 규칙, 알림 투표, 일감 후보, 차단 후보 | 4단계 |
| `work-bot` | 메신저 콜백과 갈래, 현황판 | 6·8단계 |
| 기존 `llm-wiki`, `ontology`, `software-factory` | 위키·담당 찾기, 기록 읽기, 구현 고리 | 이어서 사용 |

새 저장소는 그 단계를 시작할 때 만든다. 그 전까지 설계는 `areas/`에 둔다.

## 폴더

| 경로 | 내용 | 상태 |
|---|---|---|
| `record/` | 봇 공통 기록: span 속성 키, 레코드 검사, 제안 형식, 판정 라벨 | 코드 |
| `otelrecord/` | `record.Run`을 OTel span 트리로 기록, GenAI·Langfuse 속성 이름 대응, traceparent 전파 | 코드 |
| `reconcile/` | 일일 대사: 불일치, 침묵, 등록 안 된 봇, 수집 멈춤 | 코드 |
| `callog/` | 봇이 실행마다 남기는 호출 기록(`<날짜>.jsonl`, UTC 하루 한 파일)과 봇별 trace 수 세기 | 코드 |
| `cmd/reconcile-daily` | 일일 대사 명령. 문제나 수집 오류가 있으면 종료 코드 1, 인자 오류는 2 | 코드 |
| `sfjournal/` | software-factory SQLite 저널을 읽기 전용으로 읽어 `record.Run`으로 바꿈. 대응표는 `docs/sf-journal-mapping.md` | 코드 |
| `cmd/sfjournal-convert` | 저널 변환·검사 명령. 검사 실패가 있으면 종료 코드 1, 옵션·저널 열기·모르는 outcome은 2 | 코드 |
| `schema/bot-record.yaml` | 기록 스키마 원본 | 0단계 |
| `areas/01-review` ~ `areas/09-virtual-users` | 단계별 설계, 끝 조건, 지킬 것 | 설계 |
| `docs/` | 단계 계획, 스키마 설명, 지표, 위험, 출처 | 설계 |

## 일일 대사 실행

```sh
go run ./cmd/reconcile-daily -expect expect.json -calls-dir DIR -traces-file FILE [-day YYYY-MM-DD] [-json]
```

- 하루는 UTC `[00:00Z, 다음 날 00:00Z)`이고 `-day` 기본값은 UTC 기준 어제다.
- 호출 수는 그날 호출 기록에 나온 서로 다른 `trace_id` 수다. 재시도는 같은 trace에 붙는다.
- 예시 입력은 `cmd/reconcile-daily/testdata/`에 있다.

## 검증

```sh
gofmt -l .
go vet ./...
golangci-lint run
go test -race ./...
```

## 확인한 것과 못 한 것

- 확인: `record/`, `reconcile/` 단위 테스트와 `go vet`. 검사를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- 확인: `callog/`, `cmd/reconcile-daily` 단위 테스트. 가드(trace 중복 제거, 파일 없음·다른 날·깨진 줄 오류, nil을 빈 맵으로, 수집 실패 시 nil 전달, 종료 코드 1)를 하나씩 빼면 테스트가 실패하는지도 확인했다.
- 못 함: 그날 호출 기록 파일이 없으면 수집 실패로 보므로, 호출형 봇(`min_runs: 0`)만 있어 아무 일도 없는 날에도 실패가 난다. 운영 뒤 거짓 경보가 잦으면 다시 정한다.
- 확인: `sfjournal/`, `cmd/sfjournal-convert` 단위 테스트. 가드(읽기 전용, 경로 `?`·`#` 거부, 열·표 없음, 모르는 outcome 멈춤, 끝나지 않은 실행 제외, timeout 대응, 검사 실패 기록, 옵션 검사, 종료 코드 1)를 하나씩 빼면 테스트가 실패하는지도 확인했다. 실제 저널 세 개 복사본 변환 결과는 `docs/sf-journal-mapping.md`.
- 못 함: 저널이 WAL 모드로 쓰이는 중일 때의 읽기 전용 열기(복사본으로만 확인), 저널 자동 복사.
- 못 함: Langfuse에서 trace 수 읽기(#21), 예약 실행·알림, 봇 쪽 `callog.Append` 연동.
- 못 함: Langfuse·OTel Collector 실제 연결, 재채점 작업, 1~9단계 구현.
