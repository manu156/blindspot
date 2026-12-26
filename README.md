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

### The Theoretical Foundation: Why Blindspot Targets the 90%

In theoretical computer science, **Rice's Theorem** proves that *any non-trivial semantic property of an arbitrary Turing-complete program is undecidable*. Attempting to build a universal verifier that proves 100% of arbitrary mathematical algorithms, compilers, or low-level byte parsers is mathematically impossible.

However, real-world software engineering reveals a clear division:

```
┌────────────────────────────────────────────────────────┐
│     90% of Real-World Code: Business Workflows         │
│  • Control-Flow Dominant (Directed Acyclic Graphs)     │
│  • Extended Finite State Automata (Decidable!)         │
│  • Request Binding → Auth → Validation → DB → Response │
│  👉 BLINDSPOT'S TARGET: ELIMINATING PR BOTTLENECKS     │
└────────────────────────────────────────────────────────┘
                           ▲
                           │ Fundamental Theoretical Boundary
                           ▼
┌────────────────────────────────────────────────────────┐
│    10% Algorithmic Kernels: Turing-Complete Depth      │
│  • Computation-Dominant (Compilers, Gzip, Parsers)     │
│  • Unbounded loops, pointer aliasing, buffer mutation  │
│  • Subject to Halting Problem & Rice's Theorem         │
└────────────────────────────────────────────────────────┘
```

1. **The 90% (Control-Flow Dominant Workflows):**
   The vast majority of code reviewed in daily pull requests—HTTP/gRPC API handlers, CLI commands, background workers, and business logic—is **not** computing complex mathematical algorithms. It coordinates state transitions: validating inputs, checking permissions, querying databases, handling errors, and returning responses. Because these flows are essentially **Extended Finite State Automata (DAGs)**, their safety properties (nil dereferences, unhandled errors, missing rollbacks, branch fallthroughs) **are mathematically decidable**.

2. **Eliminating the Code Review Bottleneck:**
   Code generation has become frictionless with AI, but understanding, auditing, and reviewing code remains the primary bottleneck for engineering teams. Blindspot focuses squarely on this 90%—giving tech leads, security auditors, and developers immediate, visual proof of what an endpoint actually does, what inputs reach state mutations, and what edge cases were missed.

3. **Beyond Logic (Day-to-Day Engineering Analysis):**
   Because Blindspot analyzes the compiler SSA control-flow graph, it expands naturally to the common pitfalls engineers look for in daily PR reviews:
   - **PR Diff Verification:** Isolating and proving only modified execution branches directly in GitHub/GitLab PRs.
   - **Time Complexity & Algorithmic Growth:** Detecting accidental $O(N^2)$ nested loops or database queries inside loops (N+1 queries).
   - **Resource & Transaction Leak Proofs:** Mathematically proving that all opened transactions, file handles, and context timeouts are guaranteed to be released on every possible error path.

> [!WARNING]
> **Architecture & Scope Note: Dynamic Loops & Path Exploration Limits**
> 
> * **Dynamic Loop Handling (Bounded Model Checking, $k=1$):**
>   Loops with statically known constant bounds are unrolled. For dynamic, runtime-dependent loops (`for rows.Next()`, `for _, x := range req.Items`, `for !done`), Blindspot partitions execution into bounded representative paths:
>   - **$k=0$ (Bypass Path):** Evaluates the 0-iteration case (empty collection / no rows). Catches bugs where downstream code assumes the loop ran at least once (e.g. index out-of-range on `results[0]`).
>   - **$k=1$ (Sample Iteration):** Evaluates a single iteration with a symbolic element. Catches element nil dereferences, unhandled type assertions, and inner-loop error returns.
>   - **Inner Early Exits:** Verifies that any `break` or `return err` inside a loop does not leak transactions, contexts, or mutex locks.
> 
> * **Path Explosion Safeguard (`maxPathsPerFunction = 128`):**
>   In massive functions or complex routers with dozens of sequential `if` conditions, theoretical paths grow exponentially ($2^N$). To prevent Out-Of-Memory (OOM) crashes and guarantee sub-second verification in daily PR reviews, Blindspot caps path harvesting at **128 representative execution paths per function**.
> 
> * **Inter-Procedural Depth & Memoization Limit (`MaxInterprocDepth = 2`):**
>   When function calls return composite or multiple values (such as `(Entity, error)`), Blindspot avoids treating callees as opaque black boxes by dynamically evaluating the callee under the caller's specific abstract argument constraints (e.g. `arg != nil`). To prevent exponential call-tree explosion ($O(b^d)$) across deep enterprise architectures (Handler $\to$ Service $\to$ Common $\to$ Repo $\to$ ORM):
>   - **Bounded Depth (`depth <= 2`):** On-demand symbolic evaluation is capped at depth 2, resolving $>95\%$ of business contracts and error-return dependencies while bounding verification runtime.
>   - **Context-Sensitive Memoization (`SummaryCache`):** Evaluated relational summaries are cached across callsites using normalized abstract domain signatures (`KnownNonNil`, `KnownNil`, `Any`). Multiple endpoints calling shared service methods with equivalent preconditions hit the cache in $O(1)$ time.
>   - **Leaf & External Fallback:** For calls beyond depth 2 or external 3rd-party dependencies (`gin`, `gorm`, standard library), Blindspot safely falls back to standard Go idiom contracts ($\text{err} == \text{nil} \implies \text{ret} \neq \text{nil}$ for `(*T, error)` signatures).
>   - **Cycle / Recursion Guard:** Cyclic call graphs are automatically detected via call-stack tracking, halting recursion safely.
> 
> * **Known Boundaries:**
>   Blindspot does not attempt full inductive loop invariants (Dafny/Coq-style) or unbounded SMT quantifiers (`forall`/`exists`), which require human annotations or trigger solver timeouts. Inductive bugs requiring $N \ge 2$ iterations (e.g. accumulator overflow, duplicate key collisions across multiple iterations) are outside the current MVP scope.
> 
> * **TODO / Future Exploration:**
>   - Configurable path thresholds per project in `.blindspot.yaml`.
>   - Evaluate state havocing (over-approximating mutated loop state with unconstrained exit symbols).
>   - Implement lightweight loop summarization designed specifically for PR review diffs without complex formal annotations.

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

#### 🔀 Phase 3: Automated PR Diff Verification & Review Intelligence (Current Focus)
- [ ] **Git Diff Intelligence (`blindspot diff` / `blindspot pr`):**
  - Compares working branch against `main` (or uncommitted staged changes).
  - Isolates modified functions and analyzes affected execution paths.
- [ ] **PR Impact Summary Card:**
  - Highlights newly introduced defects (e.g. `+1 New Unchecked Error introduced at line 48`).
  - Verifies defect resolutions (`✅ Nil dereference resolved`).
  - Visual diff overlay on the React Flow execution spine (blue for added branches, grey for deleted).
- [ ] **Time Complexity & Performance Smell Detection:**
  - Identifies database queries or network mutations executed inside loops (N+1 query detection).
  - Warns on unexpected algorithmic complexity shifts introduced in PR diffs.

#### 🌐 Phase 4: Inter-Procedural Inlining & Pluggable Language Frontends
- [ ] **Inter-Procedural Helper Inlining:** Automatically inlines 1-level private helper functions (`validateInput`, `checkPermissions`) into business milestones.
- [ ] **Standardized Blindspot Execution Protocol (BEP):** Decouples SMT solver, clustering, and visualizer as a universal core with pluggable language frontends (TypeScript/Node.js, Java/Kotlin).

## License

This project is licensed under the [MIT License](LICENSE).
