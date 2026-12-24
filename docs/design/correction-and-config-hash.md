# 교정 판정·요약의 호출처와 설정 해시 계산

- 대상 이슈: bot-loop/bot-record#32
- 상태: 정함. 호출 코드는 아직 없음
- 기준 코드: `bot-runtime` `0ef809c`, `review-bot` `8b5e519`

## 호출처

두 함수를 부르는 곳은 `review-bot`. 되돌림·후속 수정 추적과 주간 보고가 그 저장소에 있음. `bot-record`에는 판정 규칙만 둠.

### `record.CorrectedWithin`

- 호출처: `reviewbot score followup`(`score.FollowUps`)에 30일·90일 창을 더해 부름
- 지금 `FollowUps`는 창이 14일로 고정(`FollowupWindow`). 창을 인자로 받아 그 창 끝까지 커밋을 따라가야 함

| 인자 | 넘기는 값 |
|---|---|
| `mergedAt` | 머지 커밋의 커밋 시각 |
| `fixes` | 후보 가운데 `Kind`가 `revert`, `fix`인 것의 `CommittedAt`. `same_lines`는 뺌 |
| `now` | 후속 커밋을 모은 실행 시각 |
| `window` | `record.Window30d`, `record.Window90d` |

- `decided`가 false면 score를 남기지 않음
- `corrected`가 false여도 끝까지 못 따라간 줄이 있거나(`untracked`) PR이 넣은 줄이 없으면(`no_added_lines`) score를 남기지 않음. 14일 채점과 같은 기준
- score 이름은 `revert_or_fix_within_30d`, `revert_or_fix_within_90d`. 14일과 같이 값은 후보이고 확정은 사람 라벨
- 실행 주체는 주간 수집과 같이 사람이 자기 권한으로 실행

### `record.Summarize`

- 호출처: `reviewbot report --week`의 「첫 사람 리뷰까지 시간」(bot-loop/review-bot#17)
- `weekly/report.go`의 중앙값·최댓값 직접 계산을 바꿔 평균까지 함께 출력. 값의 단위는 시간

### 필요한 판

- 두 함수는 `v0.1.1` 태그에 없음. 새 태그를 내고 `review-bot`의 `go.mod`를 올려야 함

## 설정 해시(`bot.config_hash`)

계산은 `bot-runtime`의 `eval.Settings.Hash`. 평가와 운영 기록이 같은 함수를 써야 값을 맞대어 볼 수 있어 `bot-record`에 다시 구현하지 않음.

- 입력: 아래 필드를 이 순서로 Go `encoding/json.Marshal`
- 출력: SHA-256 16진 소문자의 앞 16자

| JSON 필드 | 값 |
|---|---|
| `provider`, `model` | 정의의 모델. 선언형 봇은 하나 |
| `reasoning_effort` | 추론 강도. 정의의 `bot.yaml` `models[0].reasoning_effort` |
| `prompt` | 프롬프트 파일 내용. CRLF는 LF로 |
| `skills` | 정의 디렉터리의 나머지 파일(상대 경로 → 내용, CRLF는 LF로). `bot.yaml`, 프롬프트, `eval/`, 점으로 시작하는 이름은 제외. 없으면 `{}` |
| `tools` | 정의의 도구 목록. 순서가 바뀌면 해시도 바뀜 |

- 맵 키는 정렬되고 `<`, `>`, `&`는 `\u003c` 꼴로 적힘
- 검산 값: `{"provider":"p","model":"m","reasoning_effort":"low","prompt":"\u003ca\u003e\n","skills":{},"tools":["t"]}` → `0982088324baa39a`
- 호출처: `bot-runtime`이 실행마다 `record.Run`을 만드는 곳(bot-loop/bot-runtime#30)
- 선언형이 아닌 봇과 `bot-runtime` 밖에서 도는 봇이 위 여섯 값을 채울 수 없으면 속성을 넣지 않음. 일부 값만으로 만들지 않음

## 남은 것

- 30일·90일 재채점 구현과 결과를 적을 자리. 담당 이슈 없음
- 운영 실행에 `bot.config_hash`를 적는 호출. `bot-runtime`에 `eval.LoadSettings`와 `Settings.RecordHash`는 있고, 부르는 워커는 아직 없음(모델 호출 bot-loop/bot-runtime#25, 실행 기록 bot-loop/bot-runtime#30)
