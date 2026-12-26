<div align="center">

# AtomPatch: AI 코딩 에이전트를 위한 사전 커밋 AST 및 크로스파일 의존성 전파 검증 기반 원자적 트랜잭션 코드 패치 엔진

**외부 의존성 0개의 ACID 섀도우 스테이징 코드 패치 엔진, 4-Tier 이중 게이트 리졸버 & MCP 서버**

[![Research Paper (PDF)](https://img.shields.io/badge/Paper-PDF%20(9%20Pages)-b31b1b?style=for-the-badge&logo=adobeacrobatreader&logoColor=white)](paper/atompatch_paper.pdf)
[![arXiv Bundle](https://img.shields.io/badge/arXiv--Ready-LaTeX%20Bundle-0072B2?style=for-the-badge&logo=latex&logoColor=white)](paper/arxiv_bundle.tar.gz)
[![CI](https://img.shields.io/github/actions/workflow/status/toddsky04-alt/atompatch/ci.yml?style=for-the-badge&label=CI)](https://github.com/toddsky04-alt/atompatch/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/Release-v0.1.0-009E73?style=for-the-badge)](https://github.com/toddsky04-alt/atompatch/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-334155?style=for-the-badge)](LICENSE)

[**영문 논문 PDF (9쪽)**](paper/atompatch_paper.pdf) · [**한국어 논문 요약 & arXiv 가이드**](paper/PAPER.ko.md) · [**LaTeX 원고**](paper/main.tex) · [**arXiv 번들**](paper/arxiv_bundle.tar.gz) · [**English README**](README.md)

*시리즈 1호 자매 연구:* [**NoEcho**](https://github.com/toddsky04-alt/noecho) — *Append-Only 시맨틱 델타를 통한 코딩 에이전트의 이차 에코 증폭 및 스래싱 루프 제거*

</div>

---

## 연구 논문 및 4대 재현 실험 요약 (`v0.1.0`)

> **논문 제목:** *AtomPatch: Atomic Transactional Code Patching with Pre-Commit AST and Cross-File Propagation Verification for AI Coding Agents*  
> **핵심 기여:** 기존 엄격 문자열 치환(`StrReplace`)은 탭/공백 들여쓰기나 줄번호 오차만으로 실패하고, 단순 퍼지 매칭은 중복 블록을 오적용(코드 오염)하며, 파일별 순차 쓰기는 중간 실패 시 디스크를 부분 오염 상태로 남깁니다(최신 AAMAS 2027 연구에 따르면 부분 오염 상태에서 에이전트 Recovery@1은 **11.9%~23.9%**에 불과). **AtomPatch**는 1..$M$개 파일 편집을 메모리 내 섀도우 오버레이에서 선실행하고 **4-Tier 이중 게이트 리졸버 → 사전 AST/구문 게이트 → 크로스파일 심볼·인자 개수 전파 게이트**를 모두 통과할 때만 디스크에 원자적으로 커밋합니다.

| 연구 항목 | 범위 | 실측 검증 결과 (`eval/results/benchmark_results.json`) |
|---|---|---|
| **이론 (정리 1~3)** | 수학적 증명 | 비원자적 멀티파일 오염 연쇄($1-(1-p)^M$ vs ACID $0$), $(\tau,\delta)$ 이중 게이트 건전성, 2계층 캐시 API 사전 차단 우월성 증명 |
| **Study 1** | 180태스크 (유효 125 + 적대적 트랩 55) | 유효 드리프트 복구율 **20.0% → 100.0%**, 적대적 트랩 오적용률 **100.0% → 0.0%**, 최종 **F1 100.0%** (0.85 ms) |
| **Study 2** | 60개 실전 멀티파일 트랜잭션 (Go/Py/TS) | 저장소 오염률(CRSR) **75.0% → 0.0%**, 크로스파일 전파 **F1 100.0% (30/30)**, 사전 구문 차단 **100.0% (15/15)**, SHA-256 롤백 무결성 **100.0%**, 평균 오버헤드 **0.196 ms** |
| **Study 3** | 라이브 `go test`/`pytest` + 3사 API | 테스트 서브프로세스 대비 **651배~2,272배 빠른 차단**, 2계층 캐시 API 복구 비용 **-34.4% ~ -89.9% (1.5배~9.9배 절감)** |
| **Study 4** | 240태스크 5단계 절제 + 24점 히트맵 | 안전 실행률 `39.6% → 70.8% → 81.2% → 87.5% → 100.0%`. 24점 히트맵으로 $(\tau,\delta)$ 동시 필요성 입증 |

<p align="center">
  <img src="paper/figures/fig_resolution.png" alt="Study 1 드리프트 복구 및 트랩 방어" width="94%" />
  <img src="paper/figures/fig_atomic_propagation.png" alt="Study 2 멀티파일 ACID 및 크로스파일 전파 검증" width="94%" />
  <img src="paper/figures/fig_interception_cost.png" alt="Study 3 사전 차단 속도 향상 및 3사 복구 비용 절감" width="94%" />
  <img src="paper/figures/fig_pareto_ablation.png" alt="Study 4 5단계 절제 및 (tau, delta) 히트맵" width="94%" />
</p>

---

## 빠른 시작 & 논문 원커맨드 재현

```bash
git clone https://github.com/toddsky04-alt/atompatch.git
cd atompatch

# 1) 빌드 및 4단계 ACID 데모 실행 (Go 1.24+, 외부 의존성 0개)
make build
./bin/atompatch demo

# 2) 원커맨드 MCP & 스킬 설정 생성
./bin/atompatch init --write

# 3) 논문 전체 4개 실험 + 4개 벡터 그래프 + PDF + arXiv 번들 원커맨드 재현
make paper
```

---

## 인용 (BibTeX)

```bibtex
@article{atompatch2026,
  title   = {AtomPatch: Atomic Transactional Code Patching with Pre-Commit AST and Cross-File Propagation Verification for AI Coding Agents},
  author  = {{toddsky04-alt (AtomPatch Research)}},
  year    = {2026},
  month   = {December},
  note    = {Software and reproducible evaluation suite available at \url{https://github.com/toddsky04-alt/atompatch}},
  url     = {https://github.com/toddsky04-alt/atompatch}
}
```

## 라이선스

MIT License ([LICENSE](LICENSE))
