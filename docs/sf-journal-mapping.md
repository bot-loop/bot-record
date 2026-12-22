# software-factory 저널 대응표

- 이슈: #4
- 읽는 곳: software-factory `internal/journal/journal.go`의 `runs`·`steps` 표(2026-12-22 main 기준). 그 저장소 코드는 가져오지 않고 SQL로 직접 읽는다.
- 코드: `sfjournal/`(읽기, 변환), `cmd/sfjournal-convert`(변환·검사 명령)
- 범위 밖: OTel·Langfuse 송신(#19·#20), Score 변환, `findings`·`context_pages`·`checks` 표

## 실행

```sh
sfjournal-convert -journal PATH -repository owner/name -trigger human [-out runs.jsonl]
```

- 저널은 읽기 전용(`mode=ro`)으로 연다. 못 열면 저널을 복사해서 다시 시도한다(자동 복사는 하지 않음).
- 트리거는 저널에 기록이 없어 사람이 정해 넘긴다(`human|schedule|interject|bot`).
- 종료 코드: 검사 실패 0건이면 0, 있으면 1, 옵션·저널 열기·모르는 outcome이면 2.
- `-out`은 바꾼 `record.Run`을 한 줄에 하나씩 JSONL로 쓴다(검사 실패 실행 포함).

## 실행 대응

| 저널 | record | 규칙 |
|---|---|---|
| 고정 | `bot.id` | 옵션 `BotID`, 기본 `software-factory` |
| `factory_version` | `bot.version` | 비면 `unknown` |
| 옵션 | `bot.trigger` | 명령 인자 |
| `task_id` | `bot.task_key` | 그대로 |
| `outcome`, `cause` | `bot.execution_status` | 아래 표 |
| 고정 | `bot.data_scope` | `internal` |
| 옵션 | `bot.repository` | 명령 인자 |
| `started_at`, `ended_at` | `Run.Start`, `Run.End` | 밀리초 → UTC |
| `ended_at - started_at` | `bot.latency_ms` | 밀리초 정수 |
| `cost_micros` | `bot.cost_usd` | `micros / 1e6`, 0이어도 넣음 |
| `url` | `bot.output_ref` | 비면 넣지 않음 |
| `url` | `bot.pr_number` | `/pull/<숫자>`로 끝날 때만 |
| `pushed_sha` | `bot.review_sha` | 사람 검토에 올라간 커밋. 비면 넣지 않음 |
| `merge_sha` | `bot.merge_sha` | 비면 넣지 않음 |

## outcome 대응

| outcome | cause | `bot.execution_status` |
|---|---|---|
| `published`, `no_change`, `skipped`, `waiting` | 무엇이든 | `success` |
| `failed` | `timeout` | `timeout` |
| `failed` | 그 밖 | `failure` |
| `interrupted` | 무엇이든 | `failure` |
| `blocked`, `escalated` | 무엇이든 | `undecidable` |
| 그 밖 | | 변환을 멈추고 오류 |
| (`ended_at` NULL) | | 변환하지 않고 `skipped_open`으로 셈 |

`skipped`·`waiting`을 `success`로 둔 것은 실행기가 정상으로 끝낸 경우라서다. 다르게 볼 근거가 생기면 이 표만 고친다.

## 단계 대응

| 저널 | record | 규칙 |
|---|---|---|
| `name` | `Step.Name` | 그대로 |
| `started_at`, `ended_at` | `Step.Start`, `Step.End` | 밀리초 → UTC |
| `ok` | `bot.execution_status` | 참 `success`, 거짓 `failure` |
| `attempt` | `bot.attempt` | 정수 |
| `model` | `gen_ai.request.model` | 비면 넣지 않음(그 단계는 `StepOther`) |
| `model` | `gen_ai.provider.name` | 모델이 있을 때만. 접두사 `claude` → `anthropic`, `gpt`·`o1`·`o3`·`o4`·`codex` → `openai`, 그 밖 → `unknown` |
| `cost_micros` | `bot.cost_usd` | 0보다 클 때만 |
| `prompt_sha` | `bot.prompt_version` | 비면 넣지 않음 |

## 대응 안 되는 열

| 열 | 이유 | 후보 |
|---|---|---|
| `runs.title` | 일감 제목. 원문이라 기록하지 않음 | 없음 |
| `runs.detail`, `steps.detail` | 원문(검토 요청 본문, 오류 출력) | 저장 위치를 `bot.output_ref`로 남기는 방식은 나중 |
| `runs.attempts` | 단계의 `bot.attempt`로 복원 가능 | 없음 |
| `runs.bug` | 결함 일감 표시 | `bot.category` 후보 |
| `runs.settled`, `settled_at`, `merged_head`, `merged_at` | 사람 결과 | Score(`applied_before_merge` 류, 무수정 머지는 #5) |
| `runs.reverted_at` | 머지 뒤 되돌림 | Score `revert_or_fix_within_14d` |
| `runs.cause` | 상태 대응에만 씀 | 스키마에 키를 둘지 결정 필요 |
| `runs.base_sha`, `ci_sha` | 스키마에 키 없음 | 필요하면 `bot.base_sha` 추가 검토 |
| `runs.agent_version` | 에이전트 CLI 판 | `bot.agent_version` 추가 검토 |
| `runs.reminded_at` | 운영용 | 없음 |
| `steps.turns` | 에이전트 턴 수 | 없음 |
| `context_pages`, `findings`, `checks` 표 | 다른 층의 기록 | 리뷰 지적은 1단계 `finding_label`과 함께 |

## 실행 결과 (2026-12-22, 저널 복사본)

| 저널 | runs | converted | skipped_open | missing_version | unknown_provider | invalid |
|---|---|---|---|---|---|---|
| software-factory | 12 | 12 | 0 | 0 | 0 | 0 |
| llm-wiki | 0 | 0 | 0 | 0 | 0 | 0 |
| ontology | 0 | 0 | 0 | 0 | 0 | 0 |

- `llm-wiki`·`ontology`는 이 시점에 실행 기록이 없어 열 검사와 읽기만 통과한 것이다. 변환 규칙이 실제 값으로 검증된 것은 `software-factory` 12건뿐이다.
- `software-factory`는 `-out`으로 쓴 12줄을 `record.DecodeRun`으로 다시 읽을 수 있다.
