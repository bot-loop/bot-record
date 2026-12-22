# 5. 공격 차단 카드

## 원문 메모

- 게이트웨이 요청 기록이 탐지와 승인을 거쳐 게이트웨이 차단 목록으로 돌아옴
- 외부 요청 → LB/ingress → IP별 요청 보기, 대시보드 열기, 차단 확인
- 관측판이 발견 → 카드 → 사람이 누름 → 이슈·IP 차단

## 단계 계획

- 만들 것, 끝 조건, 사람 확인 지점: [docs/plan.md](../../docs/plan.md)의 「5. 공격 차단 카드 (2주, 4 뒤)」
- 지표: [docs/metrics.md](../../docs/metrics.md), 위험: [docs/risks.md](../../docs/risks.md)의 해당 행
- 모든 영역에 공통인 규칙(판정은 규칙 코드, 변경은 `record.ProposedAction` 제안과 `approval.Gate` 승인, 실행은 `record.Span`으로 기록): [AGENTS.md](../../AGENTS.md)

## 근거

- 저장소 밖 로컬 보고서 9절
- 사내 자료가 섞여 있어 저장소에는 옮기지 않는다
