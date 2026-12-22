# 7. 위키와 담당 추천

## 원문 메모

- 기획서 링크만 주면 담당 유닛 후보, 담당 직원, 누구랑 이야기해야 하는지
- 기획자는 어디에 넣을지, 누구와 연락할지 판단하기 어려움
- 그래서 LLM 위키가 있는 것. 문서만 깎는 팀이 있음

## 단계 계획

- 만들 것, 끝 조건, 사람 확인 지점: [docs/plan.md](../../docs/plan.md)의 「7. 위키와 담당 추천 (6주)」
- 지표: [docs/metrics.md](../../docs/metrics.md), 위험: [docs/risks.md](../../docs/risks.md)의 해당 행
- 모든 영역에 공통인 규칙(판정은 규칙 코드, 변경은 `record.ProposedAction` 제안과 `approval.Gate` 승인, 실행은 `record.Span`으로 기록): [AGENTS.md](../../AGENTS.md)

## 근거

- 공개하지 않는 로컬 조사 보고서. 사내 자료가 섞여 있어 저장소에 옮기지 않는다
