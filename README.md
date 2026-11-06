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

---

### Quickstart

#### 1. Zero-Friction Project Scan (Use Case 2)
Scan an entire Go package or repository, automatically classifying routes, CLI commands, workers, and public APIs:
```bash
# Scan current project and launch the Project Hub visualizer
blindspot

# Scan a specific directory or package
blindspot ./testdata

# Run formal verification without starting the web server (CI / headless mode)
blindspot ./... --no-serve -o blindspot-report.json
```

#### 2. Single-Function Deep Dive
```bash
blindspot analyze --file handler.go --func ProcessOrder --serve
```

---

### Product Roadmap

#### 🟢 Phase 1: Formal Verification Engine & Mathematical Ground Truth (Completed)
- [x] **Go SSA Path Harvester:** Precise branch extraction with loop-bounding and branch condition parsing.
- [x] **Z3 SMT Pruning:** Eliminates mathematically unreachable paths; guarantees zero hallucinated execution routes.
- [x] **8 Core Formal Checkers:**
  1. *Nil Pointer Dereference* (Z3 SAT proof + exploit payload generation)
  2. *Slice Bounds Out-of-Range* (Linear Integer Arithmetic bounds proof)
  3. *Nil Map Assignment* (fatal runtime write panic detection)
  4. *Unsafe Type Assertion* (single-value assertion missing comma-ok)
  5. *Context & Timer Cancel Leak* (`context.WithTimeout/Cancel` missing deferred cancellation)
  6. *Unchecked Error Return* (discarded/uninspected errors reaching success terminals)
  7. *Rollback & State Mutation Leak* (uncompensated state mutations on error paths)
  8. *Silent Branch Fallthrough* (unhandled domain cases in switch/if splits)
- [x] **Interactive Web Visualizer:** Embedded React Flow canvas with milestone collapsing, linear spine layouts, nested condition tree with ancestor sticky scroll, and crimson hazard ghost nodes.

#### 🟢 Phase 2: Project-Level Entry Point Discovery & Navigation (Completed)
- [x] **Zero-Friction Project Scanning:** Run `blindspot .` or `blindspot ./pkg/...` without requiring manual `--file` and `--func` parameters.
- [x] **Automatic Entry Point Classifier:**
  - 🌐 **HTTP & gRPC API Endpoints:** Identifies routes and handlers from `net/http`, Gin, Echo, Chi, and gRPC service definitions.
  - 🚀 **CLI Commands:** Detects `func main()` and Cobra command trees (`&cobra.Command{RunE: ...}`).
  - 📦 **Public Exported Library APIs:** Catalogs public package functions and exported struct receivers.
  - ⚡ **Background Workers & Listeners:** Detects event consumers, worker routines, and cron loops.
- [x] **Project Hub UI & Quick Switcher:**
  - Categorized Entry Point dashboard ranked by hazard severity (🔴 Proven Defects, 🟡 Potential Edge Cases, 🟢 Mathematically Clean).
  - Quick Command Palette (`Cmd+K` / `Ctrl+K`) for instant fuzzy search across routes, commands, and functions.
  - Dynamic graph switching without reloading the web application.

#### 🔀 Phase 3: Automated PR Diff Verification (Current Focus)
- [ ] **Git Diff Intelligence (`blindspot diff` / `blindspot pr`):**
  - Compares working branch against `main` (or uncommitted staged changes).
  - Isolates modified functions and analyzes affected execution paths.
- [ ] **PR Impact Summary Card:**
  - Highlights newly introduced defects (e.g. `+1 New Unchecked Error introduced at line 48`).
  - Verifies defect resolutions (`✅ Nil dereference resolved`).
  - Visual diff overlay on the React Flow execution spine (blue for added branches, grey for deleted).

#### 🌐 Phase 4: Inter-Procedural Inlining & Pluggable Language Frontends
- [ ] **Inter-Procedural Helper Inlining:** Automatically inlines 1-level private helper functions (`validateInput`, `checkPermissions`) into business milestones.
- [ ] **Standardized Blindspot Execution Protocol (BEP):** Decouples SMT solver, clustering, and visualizer as a universal core with pluggable language frontends (TypeScript/Node.js, Java/Kotlin).
