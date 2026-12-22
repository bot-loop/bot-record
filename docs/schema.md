# 공통 기록 스키마 설명

원본: 공개하지 않는 근거 보고서. 기계가 읽는 판은 `schema/bot-record.yaml`, 코드는 `record/`.

기록은 span 속성과 Score 두 층이다.

- span 층: 봇 실행 한 번마다 OTel span으로 남는 사실
- Score 층: 나중에 사람·규칙·판정자가 붙이는 평가. Langfuse Score로 남는다
- trace 하나는 "봇이 맡은 일 한 건"(PR 하나, 알림 하나, 메신저 스레드 하나, 배포 하나)에 묶는다
- 같은 일을 다시 시도한 실행도 같은 trace에 붙여 실패 시도의 비용을 포함한다
- OTel GenAI 표준 이름(`gen_ai.*`)이 있는 속성은 그대로 쓴다. 나머지는 `bot.` 접두사를 붙인다



| 필드 | 층 | 뜻과 쓰임 |
|---|---|---|
| `trace_id`, `span_id`, `parent_span_id` | span | 일 한 건과 그 안의 단계·도구 호출 |
| `bot.id`, `bot.version` | span | 어느 봇, 어느 배포판(첫째 정리의 `agent_id` 확장) |
| `gen_ai.provider.name`, `gen_ai.request.model`, `gen_ai.response.model` | span | 요청한 모델과 실제 응답한 모델(날짜 포함 ID) |
| `bot.prompt_version`, `bot.rule_id`, `bot.rule_version` | span | 어떤 프롬프트와 규칙 판에서 나왔나(퇴출·회귀 비교용) |
| `bot.config_hash` | span | 프롬프트, 스킬, 추론 강도, 모델 설정의 해시(16진 소문자 16자). 설정이 바뀐 앞뒤 비교용. 계산 방법은 [설계](design/correction-and-config-hash.md) |
| `bot.input_source` | span | 입력 출처. `human`(사람) / `external_text`(외부 글) / `other_bot`(다른 봇) |
| `bot.human_review_ms` | span | 사람 검토 시간(ms, 0 이상 정수) |
| `bot.task_key` | span | Jira 키 등 일의 식별자 |
| `bot.repository`, `bot.pr_number`, `bot.review_sha`, `bot.merge_sha` | span | 리뷰한 커밋과 머지된 커밋(반영·Outdated 계산) |
| `bot.channel_id`, `bot.thread_id`, `bot.event_id` | span | 메신저 위치와 중복 제거 키 |
| `bot.on_behalf_of`, `bot.actor_chain` | span | 원래 요청한 사람과 거친 봇들 |
| `bot.trigger` | span | 사람 호출 / 예약 / 끼어들기 / 다른 봇(`invocation_trigger`와 같은 생각) |
| `bot.data_scope` | span | 고객 데이터 포함 여부(포함이면 외부 모델 거부) |
| `bot.input_ref`, `bot.output_ref` | span | 원문 대신 가려진 저장 위치 참조 |
| `bot.tool.name`, `bot.tool.readonly`, `bot.tool.result_status` | span(자식) | 도구 호출과 읽기 전용 여부, 빈 결과·실패 구분 |
| `bot.step.name` | span(자식) | 도구·모델 단계의 이름. 변환(`otelrecord`)이 넣음 |
| `bot.execution_status` | span | 성공 / 실패 / 시간 초과 / 판정 불가 |
| `bot.verified`, `bot.unverified`, `bot.refuted` | span | 확인한 것, 못 한 것, 반박된 것의 목록이나 개수 |
| `bot.confidence`, `bot.severity`, `bot.category` | span | 봇이 매긴 확신·등급·분류(규칙 상한 적용 뒤 값과 원값 둘 다) |
| `bot.expected_source` | span | 기대값을 누가 정했나(사람 / 규칙 / 지난번 결과) |
| `bot.proposed_action` | span | `{action, target, reason}` 제안(실행 권한 없음) |
| `bot.approval_status`, `bot.approved_by`, `bot.approval_bound_sha`, `bot.approval_expires_at` | span | 승인 상태와 승인자, 승인이 묶인 커밋, 만료 |
| `bot.proposal_id` | span | 제안 ID. 액션 기록 객체와 span을 잇는 키. 승인 문서의 `proposal_id`와 같은 값(UTF-8 1~128바이트, 제어 문자 없음) |
| `bot.action_type_version` | span | 제안 당시 액션 유형 정의 버전(16진 소문자 16자) |
| `bot.refusal` | span | 거부 코드. `self_approval`, `sha_mismatch`, `expired` 같은 snake_case 또는 `validation:<id>`. 오류 문구는 넣지 않음 |
| `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `bot.cost_usd`, `bot.latency_ms` | span | 비용과 지연 |
| `finding_label` | Score | 참·등급 과대·거짓·중복·근거 부족·놓침(리뷰 지적 단위) |
| `applied_before_merge`, `outdated_7d` | Score | 머지 전 반영, 7일 안 해당 줄 변경(자동) |
| `human_rating`, `judge_score`, `judge_agreement` | Score | 사람 평가, 판정자 점수, 둘의 일치 |
| `helpful_reaction`, `intervention_should_not_have` | Score | 메신저 반응, 아침 재채점의 "끼지 말았어야 함" |
| `answer_resolved`, `answer_misleading` | Score | 위키 골드셋 해결, 헛안내 |
| `assignee_accepted`, `time_to_resolve_h` | Score | 추천 담당을 그대로 썼나, 처리 시간 |
| `quiz_attempted`, `quiz_correct` | Score | 이해 확인 문제 응답과 정답 |
| `issue_created`, `p50_delta_ms` | Score | 관측 일감의 이슈 전환과 개선량 |
| `revert_or_fix_within_14d` | Score | 머지 뒤 되돌림·후속 수정(놓침 계산) |
| `revert_or_fix_within_30d`, `revert_or_fix_within_90d` | Score | 뒤늦은 교정 여부. 판정은 `record.CorrectedWithin`, 호출처는 [설계](design/correction-and-config-hash.md) |

## 교정 판정과 보고

- 창은 `[머지 시각, 머지 시각 + N일]`, 양 끝 포함
- 창 안에 되돌림·후속 수정이 있으면 교정 있음
- 교정이 없고 창이 아직 안 지났으면 판정 전. Score를 남기지 않고 "교정 없음"으로 세지 않음
- 머지 시각이 없으면 판정 전
- 수치 보고는 `record.Summarize`로 평균, 중앙값, 최댓값을 함께 출력. 표본이 없으면 "표본 없음"

## JSON 입력

- `record.DecodeRun`은 잘못된 UTF-8 바이트와 짝 없는 서로게이트 이스케이프(`\ud800`)를 거부. `botrecord-emit`은 종료 코드 2

