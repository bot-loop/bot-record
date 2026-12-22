# 3. 화면 QA

## 원문 메모

- 고객이 보는 화면에서 끝까지 되나? QA 테스트 도구(Captain QA)
- 기획서·QA 시트 → TC 생성(정적 픽스처, 동적 자동화 스크립트) → 스펙 생성 → 실행 → 결과 분석
- Playwright 시험 환경에서 실행 증거 기록, 화면 지식, 스펙 작성 규칙, 사내 모델이 TC별·전체 분석

## 단계 계획

- 만들 것, 끝 조건, 사람 확인 지점: [docs/plan.md](../../docs/plan.md)의 「3. 화면 QA (4주, 2와 병행 가능)」
- 지표: [docs/metrics.md](../../docs/metrics.md), 위험: [docs/risks.md](../../docs/risks.md)의 해당 행
- 모든 영역에 공통인 규칙(판정은 규칙 코드, 변경은 `record.ProposedAction` 제안과 `approval.Gate` 승인, 실행은 `record.Span`으로 기록): [AGENTS.md](../../AGENTS.md)

## 근거

- 저장소 밖 로컬 보고서 7절
- 사내 자료가 섞여 있어 저장소에는 옮기지 않는다
