# AtomPatch 연구 논문 요약 및 arXiv 게재 가이드 (v0.1.0)

* **영문 논문 원고 (2단 학회 포맷 LaTeX):** [`paper/main.tex`](main.tex)
* **검증된 참고문헌 (BibTeX, 14편):** [`paper/references.bib`](references.bib)
* **컴파일된 최종 PDF:** [`paper/atompatch_paper.pdf`](atompatch_paper.pdf)
* **arXiv 제출용 소스 번들:** [`paper/arxiv_bundle.tar.gz`](arxiv_bundle.tar.gz)
* **100% 재현 가능한 4-Study 평가 하네스:** `make paper` (`go run ./cmd/atompatch-bench --out eval/results`)
* **시리즈 1호 자매 논문:** [NoEcho (`toddsky04-alt/noecho`)](https://github.com/toddsky04-alt/noecho) — 관찰 채널(Observation Channel)의 이차 에코 증폭 & 스래싱 루프 제거

---

## 논문 제목
**AtomPatch: Atomic Transactional Code Patching with Pre-Commit AST and Cross-File Propagation Verification for AI Coding Agents**  
*(AtomPatch: AI 코딩 에이전트를 위한 사전 커밋 AST 및 크로스파일 의존성 전파 검증 기반 원자적 트랜잭션 코드 패치 엔진)*

---

## 핵심 학술 기여 (5가지)

### 1. 이론적 정식화 및 3대 정리 증명 (Section 2)
* **정리 1 (Non-Atomic Multi-File Corruption Cascade):** $M$개 파일을 순차 수정할 때 파일당 결함 확률 $p$에 대해 비원자적 도구가 디스크를 오염 상태로 남길 확률은 $P_{\mathrm{corrupt}}(M, p) = 1 - (1-p)^M$으로 기하급수적 증가하지만, 쓰기 전 섀도우 스테이징(ACID)은 $P_{\mathrm{corrupt}}^{\mathrm{ACID}} = 0$을 보장합니다.
* **정리 2 (Dual-Gate Uniqueness & Hallucination Soundness):** 유사도 하한 $\tau$와 비겹침 2위 후보 대비 고유성 마진 $\delta$ ($\sigma(q,c^*) \ge \tau \land \sigma(q,c^*) - \sigma(q,c_{(2)}) \ge \delta$)를 동시에 강제하면, $\delta$-유사 중복 블록에서의 오적용과 $\tau$ 미만 환각 스니펫 오적용을 모두 0%로 차단하며 **두 파라미터 중 하나라도 빠지면 치명적 오적용이 발생함**을 증명했습니다.
* **정리 3 (Pre-Commit Interception Cost & Latency Dominance):** 부분 오염 상태에서 코딩 에이전트의 1회 복구율(Recovery@1)이 $\rho \in [0.119, 0.239]$에 불과하다는 최신 연구(Anh & Luong, AAMAS 2027)와 2계층 프롬프트 캐시 가격 모델을 결합하여, 사전 커밋 차단이 테스트 실행 지연 및 API 복구 비용을 $1/\rho$배 이상 지배적으로 절감함을 증명했습니다.

### 2. 시스템 아키텍처 (Section 3)
* 외부 의존성 0개 Go 정적 바이너리 + 6-도구 stdio MCP JSON-RPC 2.0 서버 (`tx_edit`, `tx_symbol_edit`, `tx_multi_edit`, `tx_verify`, `tx_undo`, `tx_status`)
* **Gate 1 (4-Tier 캐스케이드 패치 리졸버):** Exact(고유성 가드) → Indent-Norm(탭/스페이스 자동 적응) → $(\tau, \delta)$-이중 게이트 LCS 퍼지 매칭 → Tier 4 구조적 심볼 타겟팅(`Engine.Apply` 등, 줄번호 드리프트 완전 면역)
* **Gate 2 (사전 커밋 구문 무결성 게이트):** Go `go/parser` AST, JSON, Python 어휘·들여쓰기·괄호·깊이 인식 블록 헤더 검증기, TS/JS/Rust/C/C++/Java 상태 머신
* **Gate 3 (크로스파일 심볼·인자 개수 의존성 전파 검증기):** Go `go/ast` + Python/TS/JS/Rust 심볼·시그니처 그래프를 스캔해 삭제·이름변경으로 인한 `DANGLING_REFERENCE`와 인자 개수 불일치 `ARITY_MISMATCH`를 **디스크 쓰기 전에 차단**하고 깨진 호출부 `file:line`을 즉시 반환
* **원자적 커밋 & 영구 Undo 저널 (`~/.cache/atompatch`):** 동일 디렉토리 임시파일 + `os.Rename` 원자 교체, SHA-256 사전 이미지 기록, `<1 ms` 즉시 바이트 단위 롤백(`atompatch undo`)

### 3. 4개 재현 실험 결과 (Section 4)
* **Study 1 (180개 드리프트 + 적대적 트랩 패치 검증):** 유효 드리프트 복구율 `Strict StrReplace` **20.0%** → `AtomPatch` **100.0% (125/125)**; 적대적 트랩 오적용률 `Naive Fuzzy(δ=0)` **100.0% (55/55)** → `AtomPatch` **0.0% (0/55)**, 최종 **F1 100.0%**.
* **Study 2 (60개 실전 멀티파일 리팩토링 트랜잭션 — Go/Python/TypeScript):** 디스크 저장소 오염률(CRSR) `Sequential Non-Atomic` **75.0% (45/60)** → `AtomPatch ACID` **0.0% (0/60)**; 크로스파일 전파 탐지 **F1 100.0% (30/30)**, 사전 구문 차단 **100.0% (15/15)**, SHA-256 롤백 무결성 **100.0% (15/15)**, 평균 3-Gate 오버헤드 **0.196 ms**.
* **Study 3 (라이브 `go test`/`pytest` 대비 지연 단축 & 3사 캐시 API 복구 비용):** 실제 테스트 서브프로세스 대비 **651배~2,272배 빠른 결함 차단** (`0.036~0.137 ms` vs `81.8~228.3 ms`), Anthropic/OpenAI/Gemini 2계층 캐시 API 복구 비용 **34.4%~89.9% (1.5배~9.9배) 절감**.
* **Study 4 (240태스크 5단계 절제 실험 + 24점 `(τ, δ)` 히트맵 + 자기 피드백 버그 발견):** 5단계 누적 안전 실행률 `39.6% → 70.8% → 81.2% → 87.5% → 100.0%`. 특히 Study 2 최초 실행에서 Python 타입 어노테이션 콜론(`x: float`)이 함수 헤더 말미 누락 콜론을 가리는 실제 버그(구문 차단 10/15, CRSR 8.3%)를 자체 하네스로 발견·수정(`hasTopLevelColon`)하여 15/15(CRSR 0.0%)를 달성.

---

## arXiv 업로드 가이드 (`cs.SE` 주 카테고리 + `cs.AI`, `cs.PL` 교차 등록 추천)
1. [`paper/main.tex`](main.tex) 상단 `\author{...}`에 본인 영문 성명/이메일 입력 후 `make paper` 실행
2. [https://arxiv.org/submit](https://arxiv.org/submit)에서 `paper/arxiv_bundle.tar.gz` 업로드 (LaTeX, `.bbl`, `.bib`, 4개 벡터 PDF 포함)
3. Primary: **`cs.SE` (Software Engineering)**, Cross-list: **`cs.AI`**, **`cs.PL`** 선택 후 제출 완료!
