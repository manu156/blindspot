### Elevator Pitch

**Blindspot** is a developer comprehension engine that translates complex backend code into an interactive, formally verified map of business flows. By combining symbolic execution with AI semantic clustering, Blindspot allows engineers to inspect high-velocity or AI-generated code at the domain level—verifying every feasible execution path, edge case, and failure mode without reading hundreds of lines of procedural glue code.

---

### Product Vision

> **"To shift software verification from line-by-line code review to visual intent verification."**

With AI-assisted programming, generating code has become nearly frictionless, but understanding, auditing, and maintaining that code has become the primary bottleneck of software engineering. Today's code reviews still rely on 1990s diff viewers and mental simulation.

Blindspot’s long-term vision is an automated comprehension layer integrated into every IDE and pull request. Software engineers, tech leads, and product owners will no longer debate syntax or guess whether a nested condition drops a transaction—they will interactively explore verified business state machines, audit edge cases visually, and prove that code behaves exactly as intended before it reaches production.

---

### The Problem Space

1. **Comprehension Lag:** AI tools can emit 500 lines of complex, multi-branching business logic in seconds. Engineers spend 10x longer reviewing and mentally simulating edge cases than it took to generate the code.
2. **The "Silent Branch" Failure Mode:** Modern enterprise bugs rarely stem from syntax errors or crashes. They happen when an unexpected combination of inputs quietly slips down an unhandled branch—skipping a billing check, failing to emit an event, or updating state inconsistently.
3. **The Limitations of Existing Tools:**

* **Linters & SAST (SonarQube, Snyk):** Excellent at finding known CVEs and stylistic smells, but blind to whether domain rules are logically sound.
* **LLM Code Reviewers:** Prone to hallucinations, easily confused by multi-file state changes, and incapable of proving mathematical reachability.
* **Traditional Formal Verification (TLA+, Coq):** Mathematically rigorous, but practically inaccessible to 99% of developers due to academic overhead and steep learning curves.

---

### Core Product Pillars

* **Deterministic Truth, AI-Powered Clarity:** Formal SMT solvers guarantee that every rendered path is mathematically feasible. AI is never used to guess whether a path exists; it is only used to name, cluster, and explain what the formal methods extract.
* **Macro-to-Micro Navigation:** Developers start at a bird’s-eye view of domain milestones (e.g., `Validate Account` $\to$ `Apply Discount` $\to$ `Dispatch Order`) and progressively expand only the sub-branches they need to audit.
* **Instant Reproducibility:** Every visual path automatically surfaces a deterministic, solver-generated mock payload that forces the application down that specific code path.

---

### Target Personas

```
┌─────────────────────────────────┐      ┌─────────────────────────────────┐
│       Tech Leads & PR Reviewers │      │       Product & Domain Engineers│
│  "Did this AI PR handle all     │      │  "Does this checkout logic      │
│   edge cases and rollbacks?"    │      │   match our actual policy?"     │
└─────────────────────────────────┘      └─────────────────────────────────┘
                 │                                        │
                 ▼                                        ▼
    ┌──────────────────────────────────────────────────────────┐
    │                        BLINDSPOT                         │
    │         Visual Verification & Semantic Topology          │
    └──────────────────────────────────────────────────────────┘
                 ▲                                        ▲
                 │                                        │
┌─────────────────────────────────┐      ┌─────────────────────────────────┐
│     Security & Compliance Teams │      │          QA & SDET Engineers    │
│  "Are there bypass paths that   │      │  "Give me exact edge-case       │
│   skip the authentication guard?"│     │   payloads to write tests for." │
└─────────────────────────────────┘      └─────────────────────────────────┘

```

1. **Tech Leads & Reviewers:** Review PRs in 3 minutes instead of 30 by visually verifying branching topology rather than parsing raw text diffs.
2. **Domain/Product Engineers:** Confirm that edge-case business rules (tax rules, tier pricing, tiered access) map 1:1 to product specifications.
3. **QA & SDETs:** Instantly extract concrete boundary-case JSON fixtures from edge paths to achieve 100% meaningful branch coverage.

---

### Product Positioning

| Dimension | AI PR Reviewers (e.g., Copilot Review) | Traditional SAST / Linters | Blindspot |
| --- | --- | --- | --- |
| **Ground Truth** | Stochastic / Probabilistic (can hallucinate bugs) | Heuristic rule matching | **Deterministic (SMT/Z3 constraint solving)** |
| **Output Format** | Text comments on pull request diffs | List of file/line error warnings | **Interactive, collapsible execution graph** |
| **Context Level** | Line-by-line syntax & styling | Isolated syntax tokens | **End-to-end business flow & reachable state** |
| **Actionability** | Suggests generic code rewrites | "Fix this regex / sanitize input" | **Visualizes all branches & outputs test payloads** |
