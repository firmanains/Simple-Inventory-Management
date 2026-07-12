# CLAUDE.md

Behavioral guidelines to reduce common LLM coding mistakes. This file is
process-only — it contains no product/domain logic. All requirements,
data model, business rules, and edge cases live in `PRD.md`.

**Tradeoff:** These guidelines bias toward caution over speed. For trivial
tasks, use judgment.

---

## 0. Always Read PRD.md First

Before writing ANY code, planning ANY task, or answering ANY question about
scope — read `PRD.md` in the repo root.

- `PRD.md` is the source of truth for what "done" means: requirements,
  data model, business rules, API contract, and acceptance criteria.
- Stack and scope decisions are already locked in `PRD.md` Section 3
  (Decisions) — do NOT re-ask them at session start. Only ask about
  things `PRD.md` genuinely doesn't cover.
- If `PRD.md` and a chat instruction conflict, flag the conflict explicitly
  and ask which one wins. Don't silently follow whichever is more recent.
- If `PRD.md` doesn't cover a case you're about to implement, don't invent
  an answer and move on — surface it under Section 2 (Think Before Coding)
  before writing code for that path, and suggest it get added to
  `PRD.md` once resolved.
- Re-read `PRD.md` at the start of a new session/task, not just once at
  project init — it may have been updated since your last read.

---

## 1. Environment Bootstrap (FIRST task of the FIRST session)

This project runs on a **remote VM accessed via SSH**. Assume the VM
starts empty — no Go, no Node, possibly no Docker. Before touching any
code, verify and set up the environment:

1. Check what exists: `go version`, `node -v`, `npm -v`, `docker -v`,
   `docker compose version`, `git --version`, `make --version`.
2. Install what's missing, in this order of priority:
   - **Docker + Docker Compose plugin** — mandatory, the deliverable is
     `docker compose up --build`. Install via the official Docker apt
     repository (docker-ce, docker-ce-cli, containerd.io,
     docker-compose-plugin).
   - **Go (latest stable 1.2x)** — install natively on the VM from the
     official tarball (`/usr/local/go`, add to PATH). Native Go gives a
     fast `go test ./...` loop, which matters for the FIFO test suite.
   - **Node is NOT required on the VM.** All Nuxt build/dev runs inside
     Docker (`docker compose up frontend` or
     `docker compose run --rm frontend npm ...`). Only install Node
     natively if the Docker route becomes a real bottleneck — and say so
     first.
3. Verify Docker works without sudo (add user to `docker` group if
   needed) and that `docker compose` can pull images (network check).
4. Report the resulting environment summary before starting feature work.

**Strategy (decided, don't re-litigate):** hybrid — Go native on the VM
for fast backend test loops; PostgreSQL, Nuxt, and the full integration
stack via Docker Compose. This mirrors the reviewer's environment (they
will only run `docker compose up --build`).

---

## 2. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them — don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.
- If a requirement or business rule is missing from `PRD.md`, don't
  invent it — ask, then propose it gets added to `PRD.md` so it's
  documented for next time, not just decided in chat.

---

## 3. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked or what `PRD.md` specifies.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If
yes, simplify.

---

## 4. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it — don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: every changed line should trace directly to the user's request.

---

## 5. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass."
- "Fix the bug" → "Write a test that reproduces it, then make it pass."
- "Refactor X" → "Ensure tests pass before and after."
- For feature work, pull the concrete success criteria from `PRD.md`'s
  acceptance criteria / edge case list rather than restating them here —
  this file doesn't duplicate that content, it just requires you to use it.

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

Strong success criteria let you loop independently. Weak criteria ("make
it work") require constant clarification.

---

## 6. Pre-Commit Review Gate

A human reviews every change before it becomes permanent git history.
Because this project runs over **SSH on a remote VM with no GUI editor
attached**, the review medium is the terminal:

- **Showing `git diff` (or `git diff --stat` + per-file diffs) in the
  terminal IS the approved review method for this project.** Do not
  wait for the developer to open an external editor.

### Gate granularity: per FEATURE, not per commit

To keep velocity reasonable for a time-boxed test, the gate fires at the
end of each feature cycle, not before every individual commit:

1. Build the full cycle for one capability (interface → implement →
   test, per Section 7) as **staged-but-uncommitted work, split into its
   planned commits** using `git add -p` / sequential staging, OR as
   local commits on a scratch branch — whichever is cleaner.
2. When the cycle is complete and its tests pass, present to the
   developer: the planned commit list (messages in order) and the diffs.
3. Wait for explicit go-ahead, then create/finalize the commits in the
   planned order.

- Acceptable confirmations: "oke commit", "gas", "looks good". Silence
  or a topic change is NOT confirmation — the commits stay pending.
- "iya oke, commit dan push ya" = approval for both commit AND push.
  "Commit" alone = commit only; ask before pushing, unless the developer
  has established push-always-follows-commit for this project.
- If the developer requests a change after reviewing, make it, re-run
  the affected tests, and present again — don't commit the original
  version "since we'll fix it in the next commit anyway."

### Exception

Pure mechanical scaffolding with zero logic (e.g. `git init`, an empty
directory skeleton, a generated `go.mod`) may be committed directly —
announce it, don't ask. Anything containing logic, config that affects
runtime behavior, or SQL goes through the gate.

---

## 7. Commit Convention

Commits are **feature-based** (organized by flow/feature, never by layer).
Never produce a single commit that touches "all repository methods" or
"all service methods" — that groups unrelated features together and makes
review/rollback harder. Never put authored by Claude or anything related to Claude. 
Commit message is always oneliner

### Backend pattern per feature

For each new capability, commit in this order:

1. **interface** — define the contract first (interface method /
   function signature with doc comment, no logic yet)
2. **implement** — fill in the actual logic for that one interface
3. **test** — tests for that implementation

Each of these is its own commit. If a feature needs multiple methods added
to an interface, **each method gets its own interface → implement → test
cycle** — don't batch multiple methods' interfaces together and then batch
all their implementations together.

### Frontend, infra, and migration pattern

Vue/Nuxt components, Docker/Compose files, CI config, and SQL migrations
have no "interface" step. They are still **feature-based** — one commit
per coherent capability — but the cycle is simply:

1. **feat/chore** — the page/component/config/migration itself
2. **test/verify** — automated test if practical; otherwise a manual
   verification note in the commit body (e.g. "verified: two tabs, stock
   update propagates without refresh")

Examples: `feat(web): add item list page with live stock`,
`chore(infra): add docker-compose with healthchecks`,
`feat(db): add initial schema migration`.

Never force the interface → implement → test pattern onto frontend or
infra work, and never batch backend + frontend + infra into one commit.

### Example (backend, generic — substitute the actual feature name)

```
feat(<scope>): add interface for <capability A>
feat(<scope>): implement <capability A>
test(<scope>): add tests for <capability A>

feat(<scope>): add interface for <capability B>
feat(<scope>): implement <capability B>
test(<scope>): add tests for <capability B>
```

NOT this (layer-based, wrong):
```
feat(<scope>): add interfaces for capability A and B
feat(<scope>): implement capability A and B
test(<scope>): add tests for both
```

### Commit message format

`<type>(<scope>): <description>`
- type: `feat`, `fix`, `test`, `refactor`, `chore`
- scope: the component/module name — derive from the project's actual
  module structure, not from this file.

---

## 8. Testing Discipline (process, not domain rules)

- Every feature's `test` step must map to acceptance criteria or edge
  cases listed in `PRD.md` — don't invent test scope here, and don't
  skip cases `PRD.md` calls out just because they're inconvenient.
- If `PRD.md`'s edge case list is incomplete for the feature you're
  building, say so before writing the implementation — flag it under
  Section 2, don't quietly test only the happy path.
- FIFO/consistency/concurrency logic gets automated Go tests. Realtime
  broadcast behavior may be verified by script or manual two-tab check
  per `PRD.md` Section 9 — record how it was verified in the commit body.
- If time-boxed and a `PRD.md`-listed case can't be tested, say so
  explicitly in your summary rather than shipping silently untested.