<!--
Sync Impact Report
==================
Version change: 2.5.0 → 2.5.1
Bump rationale: PATCH. Align Principle III refactoring wording with single-commit PR workflow (keep
behavior tests intact on a green suite without forbidding tests and implementation in the same
commit) and remove external tool citation from Principle III sync metadata.

Modified principles: Principle III (clarified green-only refactoring wording); Principle VI (added Documentation-only comments rule).
Modified sections: §Governance (version).
Added sections: none. Removed sections: none.

Previous report (2.4.0 → 2.5.0, Principle III TDD expansion):
==================
Version change: 2.4.0 → 2.5.0
Bump rationale: MINOR. Principle III materially expanded with the canonical red-green-refactor TDD
discipline (failing test first recorded in cycle-log.md, mandatory test-before-implementation task
ordering, no weakening/skipping/filtering tests, real entry-point/corpus acceptance tests per
acceptance criterion, green-only refactoring, and test-strength verification). All existing
golden-corpus, stdlib testing, race-detector, real-artefact, and 90%/80% coverage-floor rules are
unchanged.

Modified principles: Principle III — added explicit red-green-refactor rules alongside
`.specify/memory/tdd-profile.md`.

Modified sections: §Governance (version and Last Amended date).
Added sections: none. Removed sections: none.

Previous report (2.3.0 → 2.4.0, lifting skill prohibitions):
==================
Version change: 2.3.0 → 2.4.0
Bump rationale: MINOR. Prohibitions are lifted and replaced by the judgement Principles III–VI
already provide. Nothing that was compliant becomes non-compliant and no principle is removed, so
this is not the MAJOR case ("removed or redefined in a backward-incompatible way"). A reviewer who
reads the removal of a whole section as MAJOR has a fair argument; it is recorded here rather than
left to be inferred.

Modified principles: Principle III — the sentence "Tests are table-driven on the standard `testing`
package" fixed the test framework and, with the prohibition below, made an assertion library a
constitutional matter. It now says tests are table-driven and run under the standard `testing`
package, and that a library layered on top of it is a dependency Principle IV decides on the case
made for it. Table-driven tests, the race detector, the coverage floors, real artefacts over mocks
and the corpus rules are untouched. No other principle changes: Principle IV still pre-approves no
module and keeps `model/` and `gatling/` stdlib-only, and Principle VI still refuses abstraction
without a current need.

Modified sections:
- Engineering Guidance (Skills) — the *Must not be followed* table is removed. Its three rows become
  *Consult when the occasion arises* entries with the occasion stated: an assertion or suite library
  (`golang-stretchr-testify` and the third-party sections of `golang-testing`), a helper a library
  already provides (`golang-samber-*`, `golang-popular-libraries`), and wiring or object lifetime
  (`golang-dependency-injection`, `golang-google-wire`, `golang-uber-dig`, `golang-uber-fx`,
  `golang-samber-do`). The `golang-testing` required-reading row no longer excludes anything, and the
  orchestrator paragraph no longer points at a list that does not exist.
- Engineering Guidance → the `golang-project-layout` carve-out — its third bullet said the
  dependency-injection question was settled because "Principle IV rules out a container". It is not
  settled by fiat: no occasion has arisen, which is a different statement and is where it now sits.
  The `pkg/` bullet stands unchanged and for its own reason — moving packages out of the repository
  root changes every published import path of a module three builds pin, which is Principle V, not a
  preference about layout.

Removed sections: *Must not be followed*, replaced by a paragraph stating that nothing is forbidden
and that a skill proposing a dependency, a layout change, a weakened gate or a lower coverage floor
is making a proposal Principles III–VI decide on its merits.

Added sections: none. Renamed principles: none.

Why now: the maintainer states the prohibitions were never theirs — the standing instruction is to
use what is warranted, judged case by case, which is what Principle IV's ask-first already is. A
blanket ban was a second, narrower rule doing the same job worse: it decided in advance a question
that belongs to the feature proposing the dependency, and it let a plan record "forbidden, not
followed" instead of thinking about whether the library would help. The gates are unchanged: no
module is pre-approved, `model/` and `gatling/` ship stdlib-only, the `deps` job in `verify.yml`
enforces that, and `AGENTS.md` still says a new dependency is asked for. Lifting the bans makes these
libraries askable, not adopted.

Templates:
- ✅ .specify/templates/plan-template.md — "stdlib `testing`, table-driven" and "no third-party
  module is pre-approved anywhere (Principle IV) … ask first" describe what this module does today
  and remain accurate; no edit.
- ✅ .specify/templates/tasks-template.md — "table-driven on stdlib `testing`" likewise; no edit.
- ✅ spec-template.md, checklist-template.md — no test-framework or dependency text; no change.
- ✅ AGENTS.md — the Never list loses "follow a skill the constitution forbids (testify, samber/*, a
  DI container)" in the same PR, as the agreement rule requires. What remains of that clause is the
  two things that are not about a library: packages stay at the repository root, and a skill's
  recommendation is not approval for a dependency. "Ask first: new deps or upgrades" is unchanged.
- ⚠️ specs/004 through specs/010 record the prohibitions as they stood when each was planned. They
  are the history of decisions taken under 2.0.0–2.3.0 and are not rewritten.

Follow-up TODOs:
- Carried forward, still unresolved: `.claude/skills/speckit-tasks/SKILL.md` says test tasks are
  OPTIONAL, which Principle III contradicts. Spec-kit managed and reinstalled on upgrade, so it is
  recorded here rather than patched.
- Carried forward: `.copier-answers.yml` still records the pre-v2.0.0 Structure and Architecture
  text. The file forbids manual edits and is rewritten by `copier update`.
- The skills classification is pinned to `samber/cc-skills-golang` 2.0.1 and
  `galaxio/galaxio-gatling` 2.4.0, and is re-read at every `release/X.Y.0` cut and on every
  skill-plugin update.
- Carried forward: the `toolchain` directive has no bot owner until Renovate is installed (001
  T043); until then it is bumped by hand at each `release/X.Y.0` cut, like the `golangci-lint` pin.
- New: the `deps` job proves `./model/...` and `./gatling/...` import no third-party package, and
  `go list -deps` does not walk test files. A test-only dependency would pass it today. Decide
  whether that job should cover tests when one is first proposed, rather than discovering the gap
  after it has landed.
- New: `.golangci.yml` enables `testifylint` and explicitly disables `depguard`. If a module is ever
  admitted for tests only, `depguard` with a rule is what would enforce "not in `model/` or
  `gatling/`" at lint time, and re-enabling it is the decision to take then — the `deps` job alone
  does not see test files.
- Ratification date is the scaffold date (2026-09-02); no earlier constitution existed.
-->
# parsec Constitution

## Core Principles

### I. Canonical Model First

- `model/` is the single source of truth for load-test results. Every tool package
  (`gatling/`, `jmeter/`, `k6/`, `locust/`, `phout/`) MUST convert that tool's artefacts
  into `model` types. A tool package MUST NOT export a result type of its own for
  consumers to depend on.
- **This module computes no statistic.** It decodes artefacts into `model` types and
  offers the primitives a consumer needs to compute from them — the position a sample was
  recorded at, the bounds of the run, the outcome predicate, and a way to walk the stream.
  It MUST NOT export a count, a mean, a percentile, a range or a per-interval series.
  Those are the consumer's, and `galaxio-cli` is where they are computed.
- What this module owns is the **definitions**, not the arithmetic: what counts as a
  failure, what a request position is, and where a run begins and ends. Those are what
  two implementations diverge on, and they are cheap to keep in one place. A number
  derived from them is not.
- Tool packages MUST NOT import each other; shared helpers live in `model/` or
  `internal/`.
- What a source cannot provide MUST be declared through `Capabilities`, never faked. A
  value the source does not carry is reported as absent; it is never filled with a zero,
  an average or a guess. Consumers decide how to render absence.
- A new field in `model` MUST answer a question a report asks, and its plan MUST state
  which sources supply it and which declare it absent.

Rationale: three consumers (galaxio-cli, the comet sidecar, the Galaxio backend) build on
this module. One model means each parser is written once and every consumer compares
tools on equal terms; `Capabilities` keeps an honest line between measured and missing.

### II. Version-Gated, Streaming Decoders

- Every read of a tool artefact MUST pass a version gate before any record is decoded.
  A version below the supported range MUST be refused with an error naming the version
  found and the range supported. An unknown newer version MUST decode and MUST surface a
  warning to the caller through the API; a warning MUST NOT be swallowed or sent only to
  a log.
- A codec's supported range MUST equal the range covered by its golden corpus.
  Supporting a new version means adding corpus files and widening the gate in the same
  change; a gate MUST NOT be widened on the assumption that a format did not change.
- Decoders MUST stream: every codec exposes an `io.Reader` entry point and its memory
  use MUST be bounded independently of artefact size. Length-prefixed reads MUST cap
  allocations so that a corrupt length cannot exhaust memory.
- Chunked reads and a whole-file read of the same artefact MUST produce identical record
  streams.
- Malformed input MUST return an error carrying the byte offset (line number for text
  formats) of the failure. A decoder MUST NOT panic on any input and MUST NOT use
  `recover` as a substitute for validation.

Rationale: Gatling's `simulation.log` is internal, undocumented and has already changed
once (text through 3.12.x, binary from 3.13.0); archives hold both. Refusing what we
cannot read and warning about what we have not verified is the only honest contract for
an external format, and streaming is what lets a multi-gigabyte log be reported on at all.

### III. Golden-Corpus Testing (NON-NEGOTIABLE)

- Every supported tool and version MUST have a golden corpus under
  `testdata/corpus/<tool>/<version>/`, recorded from a real run of that tool version and
  committed as produced. A hand-edited artefact is a fixture, not corpus, and MUST say so
  in its name.
- A recording MUST capture, at the moment the run is made, everything a later comparison
  will need: the artefact exactly as the tool produced it, AND the report that tool
  produced for that same run. None of it is recoverable afterwards — an archived run cannot
  be re-run, and a tool may stop producing a report in a later version, as Gatling did in
  3.13.5. A corpus entry MUST NOT be added without the run's own report unless that tool
  version genuinely produced none, in which case the entry MUST record that fact so a later
  reader knows the absence is the tool's and not the recorder's.
- Decoder output MUST be compared against the recorded record stream byte for byte (field
  for field where the record stream is stored decoded). Statistics MUST be compared
  against the report the tool itself produced for that run, within a tolerance documented
  next to the assertion together with the reason for it.
- Tests are table-driven and run under the standard `testing` package. An assertion or
  suite library layered on top of it is neither required nor forbidden here: it is a
  dependency, and Principle IV decides it on the case made for it, like any other.
  The race detector is always on: `go test -race -shuffle=on ./...` is both the CI
  command and the local verify step.
- Coverage floors: 90% for decoder packages, 80% for the module overall. A change that
  takes a package below its floor MUST NOT merge.
- Tests land with the change they cover, and a bug fix MUST include a regression test
  that fails without the fix.
- Every behavior change is driven by a test that failed first, run via the verified commands in
  `.specify/memory/tdd-profile.md`: a test exists and has been observed failing, for the right
  reason, before the code that makes it pass; failure output is recorded in
  `specs/<feature>/tdd/cycle-log.md`.
- Test tasks are not optional: `tasks.md` places each behavior's test task before its
  implementation task, and the implementation task is not started until the test is red.
- Tests are never weakened, skipped, deleted, or filtered out to reach green. When a test
  and the code disagree, `spec.md` decides which is wrong.
- Every acceptance criterion in `spec.md` has at least one acceptance or corpus test that
  exercises the real entry point.
- Refactoring happens only on a green suite while keeping behavior tests intact.
- Test strength is verified, not assumed: mutation testing on the changed files where a
  mutation tool exists, and a deliberate-mutant spot check where it does not.
- Real artefacts, not mocks: when a tool can produce the artefact, the test uses the
  artefact. Mocking is reserved for what no real integration path can reach.

Rationale: for an undocumented format the corpus *is* the specification. Byte-for-byte
agreement plus report-level tolerances are the only evidence that a decoder is correct
rather than merely plausible, and the race detector is cheap insurance for streaming code.
That evidence has an expiry: the moment a run finishes is the only moment its own report can
be captured, so an entry recorded without one is permanently unable to prove a decoder's
numbers — a gap no amount of later work can close.

### IV. Minimal, Explicit Dependencies

- `model/` and `gatling/` MUST depend on the standard library only. The `deps` job in
  `.github/workflows/verify.yml` enforces this and MUST NOT be weakened or skipped.
- Any other package MAY use a third-party module only when the plan names it, explains
  why the standard library is insufficient and records the decision in `research.md`.
  Adding or upgrading a dependency requires asking first (see Development Workflow).
- **No third-party module is pre-approved.** `github.com/caio/go-tdigest` was, for
  percentiles in a statistics package this module no longer has; with the arithmetic gone
  so is the reason. `go.mod` naming no requirement is the intended steady state, not an
  accident of the module being young.
- `go.mod` is dependency truth: `go mod tidy` MUST leave the tree unchanged, and `main`
  carries no `replace` directive.

Rationale: this module is imported by three downstream builds; every transitive dependency
becomes theirs, along with its licence, its vulnerabilities and its upgrade schedule.

### V. Compatibility-Sensitive Public API

- Before v0.1.0 exported identifiers MAY change between releases; every such change MUST
  be recorded under Changed or Removed in `CHANGELOG.md`.
- From v0.1.0 on, changing the signature or observable behaviour of an exported
  identifier, or any serialized format the module writes, is a breaking change. It MUST
  be called out in the spec, approved before implementation, recorded in `CHANGELOG.md`,
  and released as a new MINOR version while the module is at v0.x and as a new major
  module path from v1.0.0 on.
- Deprecate before removing: a superseded identifier keeps working for at least one MINOR
  release and carries a `// Deprecated:` comment naming its replacement.
- Every exported identifier MUST have a doc comment that states what it does and, for
  decoders, which tool versions it accepts.
- `CHANGELOG.md` follows Keep a Changelog and MUST be updated in the same PR as any
  user-visible change.

Rationale: a silent change here breaks report generation in galaxio-cli, ingestion in the
Galaxio backend and the sidecar at once, usually long after the release that caused it.

### VI. Idiomatic, Simple Go

- Code MUST pass `gofmt`, `gofumpt` with extra rules, `go vet` and the `golangci-lint`
  configuration in `.golangci.yml` with zero findings. A `//nolint` directive MUST name
  the linter and carry an explanation; `nolintlint` enforces this.
- Errors are values: functions return `error`, callers wrap with `%w` and inspect with
  `errors.Is` and `errors.As`. `panic` and `recover` MUST NOT be used for control flow.
- No dead code, no duplicated code, no speculative abstraction: build what the current
  spec needs. A refactor outside the scope of the current issue goes in its own PR.
- Follow the conventions already in the codebase before adding a new one; a new
  convention is named in the plan and applied consistently in the PR that introduces it.
- The complexity limits in `.golangci.yml` (function length, cyclomatic complexity,
  nesting depth) are ceilings, not targets.
- **Documentation-only comments:** Code comments MUST be used strictly for documentation (public API docs, docstrings, generated or contract documentation). Comments MUST NEVER be used to explain hacks, workarounds, or unclear code — fix the underlying code or design instead.

Rationale: a decoder library lives for years and is read far more often than it is
written. Predictable Go keeps review fast and lets downstream engineers debug through it.

## Quality Gates & Tooling

Toolchain: two directives in `go.mod`, answering different questions. The `go` directive
(1.25) is the floor a consumer may build with; it is a compatibility promise, and raising
it is recorded under Changed. The `toolchain` directive names the Go release CI and the
local gates actually run: it MUST be a release still receiving security fixes, and it is
bumped in a dedicated PR at each `release/X.Y.0` cut or when a pinned tool demands it.
`setup-go` prefers it through `go-version-file`, and `GOTOOLCHAIN=auto` — Go's default —
makes a local run use it. A tool run through `go run pkg@version` names the Go it needs
itself and MAY override `GOTOOLCHAIN` for its own step. `golangci-lint` is pinned in
`.github/workflows/verify.yml` (v2.12.2 at ratification) and upgraded only in a dedicated
PR, together with any config change the upgrade requires.

Every PR MUST be green on all CI jobs before merge:

| Gate | Command | CI job |
|------|---------|--------|
| Format | `test -z "$(gofmt -l .)"` | quick |
| Module hygiene | `go mod tidy && git diff --exit-code` | quick |
| Vet | `go vet ./...` | quick |
| Build | `go build ./...` | quick |
| Lint | `golangci-lint` (pinned) with `.golangci.yml`, over every build configuration | lint |
| Tests | `go test -race -shuffle=on ./...` | test |
| End-to-end | `go test -tags=integration` over the golden corpus; an empty run fails | e2e |
| Dependency boundary | stdlib-only check on `./model/...` and `./gatling/...` | deps |
| Vulnerabilities | `govulncheck` (pinned) over the module | vuln |
| Coverage | per-package against the floors below, enforced | coverage |
| Requirements document | the corpus probe's OpenNFR document against the published schema | nfr |
| Shell gates | every `*_test.sh` under `scripts/`, `.claude/hooks/` and `.githooks/` | quick |

Local equivalents: `gofmt -w .` before every commit; `go vet ./... && go test ./...` to
verify; `go build ./... && go test ./...` is the definition of a green commit;
`go test -tags=integration ./...` runs the integration suite.

Additional constraints:

- Integration tests sit behind the `integration` build tag, use real tool artefacts or
  binaries, and MUST `t.Skip` with a reason when the tool is unavailable rather than
  fake it.
- Coverage floors (Principle III) are measured with `go test -cover`. Until CI enforces
  them, the PR description MUST state the resulting package coverage.
- A plan for a decoder feature MUST state a throughput and peak-memory goal in its
  Technical Context and ship a `testing.B` benchmark over the largest corpus file that
  measures it. A regression against the recorded number MUST be justified in the PR.
- Decoders handle untrusted input. `gosec` stays enabled, and the allocation caps of
  Principle II are exercised by a corrupt-length corpus file.
- CI ignores changes under `**.md`, `docs/`, `specs/` and `.specify/`; a PR that touches
  only those paths merges on review alone.

### Engineering Guidance (Skills)

Coding agents here have a third-party Go skill set (`samber/cc-skills-golang`, classified against
**2.0.1**) and `galaxio/galaxio-gatling` (**2.4.0**). What follows is a rule about **reading**, not
about tooling, and it MUST NOT become a build gate: a skill is versioned outside this repository,
can drift, and may be absent for a contributor. The gate table above enforces the outcomes; the
skills are how a change is got right the first time.

**An orchestrator does not override this classification.** `golang-how-to` describes itself as
always active and loads other skills by task shape. It may therefore surface a skill whose advice
costs a dependency or a layout change, in a context where it looks apt. The classification still
binds: a skill reached through an orchestrator is the same skill, and arriving that way is not the
approval Principles III–VI require.

Three bounds apply to all of them:

- **This document wins.** Where a skill and this constitution disagree, the constitution is followed
  and the disagreement is recorded in the feature's `research.md` — the rule already in force for
  `AGENTS.md`.
- **A skill never justifies a dependency, a layout change, a weakened gate or a lowered coverage
  floor.** Those are Principles III and IV, against which a skill has no standing.
- **Unavailability blocks nothing.** Without the skill set a contributor follows Principles I–VI,
  which say the same things in less detail.

**Required reading.** Before writing code in the area named, the skill MUST be read.

| When a change… | Skill | Why it is required |
|---|---|---|
| adds, renames or changes any exported identifier | `golang-naming` | Principle V: from v0.1.0 a name is effectively permanent — changing one costs a deprecation window and a MINOR release. |
| adds or changes an error, or a path that returns one | `golang-error-handling` | Principle II requires errors carrying an offset; Principle VI requires errors as values, `%w`, `errors.Is`/`errors.As`, and no control flow by panic. |
| adds or changes a test — which is every change | `golang-testing` | Principle III is NON-NEGOTIABLE. Where it reaches for a third-party library, that is a dependency proposal under Principle IV — argued, not ignored. |
| adds an exported identifier | `golang-documentation` | Principle V requires a doc comment on each one, stating for a decoder which tool versions it accepts. |
| adds an exported type, interface or method set | `golang-structs-interfaces` | Principle I turns on what a tool package exports, and interface placement decides who imports whom. |

**Consult when the occasion arises.** SHOULD, with the occasion stated so it is a trigger rather
than a suggestion.

| Occasion | Skill | Assessment |
|---|---|---|
| a plan states a throughput or peak-memory figure | `golang-benchmark` | The benchmark rule above is a MUST; this is how it is measured and how a regression is argued in the PR. |
| decoding untrusted input — every artefact this module reads | `golang-safety`, `golang-security` | `gosec` is enabled, and Principle II's allocation caps are exactly this subject. |
| designing a constructor or a streaming API | `golang-design-patterns` | Functional options and streaming recur here. Its dependency-injection half is out (below). |
| `golangci-lint` objects, or a linter is added or upgraded | `golang-lint`, `golang-code-style` | `.golangci.yml` is the authority; the skills explain what a linter is asking for. |
| a profile shows a real bottleneck | `golang-performance` | After measurement, never before it. |
| a bug resists the obvious explanation | `golang-troubleshooting` | Cheap to reach for, and only then. |
| an exported identifier is renamed, or every call site of one must be found | `golang-gopls` | Principle V makes a rename expensive; finding the call sites mechanically beats grepping. Needs `gopls` on the machine — without it the skill is inert, which is not a reason to skip the search. |
| existing code is restructured, or an import cycle must be broken | `golang-refactoring` | Principle VI sends an out-of-scope refactor to its own PR; this is how one is kept behaviour-preserving and split into reviewable pieces. Import cycles are a recurring shape here — a codec imports the shared package, so the shared package cannot dispatch to a codec. |
| a dependency is proposed under the ask-first rule | `golang-pkg-go-dev` | Principle IV admits a module only with a stated reason; licence, CVEs and the real API are what that reason has to survive. Needs the `godig` plugin, which is not installed — the questions stand regardless. |
| a new tool package lands, or a shared helper needs a home | `golang-project-layout` | **Carve-out below** — parts of it are settled here and are not open. |
| the probe simulation, a corpus recording, or a Gatling version question | `galaxio-gatling-pro`, `gatling-versions`, `gatling-build`, `gatling-migration`, `scala-pro` | The corpus is Principle III's evidence and the probe is the only Scala here. `gatling-versions` carries the artefact-per-Gatling-line table, which is what decides whether a version can be recorded at all — it already ruled out running the probe under 3.14.x or 3.15.x, because no `gatling-picatinny` release targets those lines. |
| the Go toolchain is bumped | `golang-modernize` | At the bump, not between them. |
| an assertion or suite library is weighed for the tests | `golang-stretchr-testify`, and the third-party sections of `golang-testing` | Not forbidden. `testifylint` is already enabled in `.golangci.yml`. Adding the module is a Principle IV decision: argued in the feature's `research.md`, approved before it lands, and weighed against the fact that `model/` and `gatling/` ship stdlib-only. |
| a helper is about to be written that a library already provides | `golang-samber-lo`, `golang-samber-mo`, `golang-samber-ro`, `golang-samber-hot`, `golang-popular-libraries` | Not forbidden. Whether a module earns its place in three consumers' graphs is a Principle IV decision, argued in the feature's `research.md`. `model/` and `gatling/` ship stdlib-only, so a library reaching into either raises that question before anything else. |
| wiring or object lifetime is genuinely becoming the problem | `golang-dependency-injection`, `golang-google-wire`, `golang-uber-dig`, `golang-uber-fx`, `golang-samber-do` | Not forbidden, and no occasion has arisen: this module is imported rather than wired, and a reader is constructed from an `io.Reader`. A container today would be a dependency (IV) and an abstraction with no current need (VI) — make the case if that stops being true. |

**`golang-project-layout` — what is settled and what is open.** Principle I already fixes the tool
packages by name and the module's import paths are published, so the questions that skill opens with
are answered here — on evidence a skill does not have, not by preference:

- packages live at the repository root. `pkg/` is not used, and moving to it would change every
  import path of a module three builds depend on;
- a `main` package lives with the thing it serves — the corpus stub sits under
  `testdata/corpus/gatling/simulation/stub/`, not under `cmd/`, and that is correct;
- the architecture question is settled: this is a library of packages, not a service. Dependency
  injection is a different matter and is not settled by fiat — see the consult table: no occasion
  has arisen, and a container today would be a dependency (IV) and an abstraction with no current
  need (VI).

What is genuinely open, and grows as `jmeter/`, `k6/`, `locust/` and `phout/` arrive: when a helper
belongs in `internal/` rather than in a tool package, and where a package boundary falls once
several adapters share a problem. Principle I names `internal/` already; the skill is how to use it
well.

**Nothing is forbidden.** There is no list of skills whose advice may not be taken. A skill that
reaches for a dependency, a layout change, a weakened gate or a lower coverage floor is making a
proposal, and Principles III–VI decide it on the case made for it — in the feature's `research.md`,
before it lands, not in advance and not forever. The three bounds above are what hold: this document
wins where the two disagree, a skill's say-so is not itself a justification, and unavailability
blocks nothing.

**No occasion has arisen** for the service, transport, storage and telemetry skills —
`golang-cli`, `golang-spf13-cobra`, `golang-spf13-viper`, `golang-grpc`, `golang-graphql`,
`golang-swagger`, `golang-database`, `golang-observability`, `golang-samber-slog`,
`golang-concurrency`, `golang-context`, `golang-data-structures` — nor for
`golang-dependency-management` (Principle IV means `go.mod` names no requirement, and `go mod tidy`
is already a gate), `golang-continuous-integration` (the pipeline exists and the gate table above is
authoritative) or `golang-stay-updated`. This is a synchronous `io.Reader` library with no server,
no transport and no store. **These are not prohibitions.** Two are worth watching: decoding a log
while it is still being written (v0.0.9) is the milestone most likely to make `golang-concurrency`
and `golang-context` relevant, and when it lands they move up a tier deliberately rather than being
reached for by surprise.

**Review.** This classification is re-read at every `release/X.Y.0` cut, alongside the Principles
I–VI compliance review and in the same place, and whenever a skill plugin is updated. A
classification made against one version of a skill set is not evidence about the next, and this is
not theoretical: the first update after this section was written added four skills, one of them an
always-active orchestrator, and moved a reference a feature's `research.md` was citing by name. A
refresh diffs the skill inventory, re-checks the rules the tiers rest on, updates the versions
pinned above, and fixes every `research.md` left pointing at a file that moved.

## Development Workflow & Release Process

`AGENTS.md` holds the step-by-step procedure; the rules below are the ones it MUST NOT
contradict.

- **Spec-first.** Every feature starts as `specs/NNN-<feature>/` (spec, plan, tasks),
  committed as `docs(speckit): add NNN-<feature> spec/plan/tasks` BEFORE any `feat` or
  `fix` commit, and never folded into implementation. Spec work belongs to the milestone
  that owns the spec.
- **Milestones.** Every PR MUST carry the active milestone (the lowest-numbered open
  milestone matching the current spec) before merge; no milestone, no merge. Every issue
  a PR fixes MUST be closed when the PR lands on `main`. `scripts/check-linkage.sh --pr N`
  is the merge gate and `--for-tag vX.Y.Z` the tag gate. Three places run the latter:
  `.claude/hooks/linkage-guard.sh` before the command runs, `.githooks/pre-push` on a push
  from any client, and `release.yml` server-side, where nothing can bypass it. The first two
  are fast local failures; the last is the authority.
- **Commits.** Semantic messages (`feat(scope): … (#NNN)`); one tracked issue per commit;
  every commit green on its own; format before commit; intent, not path: squash churn
  before review.
- **Branches and PRs.** Branch from `main`. One concern per PR (feature ≠ docs). Rebase
  only: no merge commits in PR branches; stacked PRs are updated with
  `--force-with-lease`. Never force-push to `main`, never commit to `main` directly.
- **Ask first.** New dependencies or upgrades; changes to public API signatures,
  observable behaviour or serialized formats; edits to another repository; release or
  publish workflow changes.
- **Never.** Commit broken code; refactor outside the issue's scope; mock an external
  system where a real integration path exists.
- **Releases.** Trunk-based. Every minor version gets a `release/X.Y.0` branch cut from
  `main`; tags `vX.Y.Z` are pushed only on `main` or `release/*`, and the branch name
  MUST match the tag's minor version. A patch lands on `main` first and is cherry-picked
  onto the release branch. Pushing a tag triggers the release workflow (Go module proxy,
  git-cliff release notes). Never delete a release tag once deployment starts; never
  reuse a version number. Before tagging, every PR merged since the previous tag carries
  the milestone and every issue whose fix is on `main` is closed.

## Governance

- This constitution supersedes every other practice document in the repository.
  `AGENTS.md` (loaded by coding agents through `CLAUDE.md`) is the runtime guidance
  file: it MUST agree with this document, and where the two conflict this document wins
  and `AGENTS.md` is corrected in the same PR.
- **Amendment procedure.** An amendment is a PR that edits
  `.specify/memory/constitution.md`, bumps the version below, rewrites the Sync Impact
  Report comment at the top of the file, and updates `.specify/templates/*` and any
  affected guidance doc in the same PR. It is approved by a maintainer of
  `galax-io/parsec` through PR review and committed as
  `docs(speckit): amend constitution to vX.Y.Z (<summary>)`.
- **Versioning policy.** MAJOR: a principle or governance rule is removed or redefined in
  a backward-incompatible way. MINOR: a principle or section is added, or guidance is
  materially expanded. PATCH: clarification, wording or typo fixes with no semantic
  change.
- **Compliance review.** Every `plan.md` MUST complete the Constitution Check in the plan
  template before Phase 0 and again after Phase 1; each FAIL needs a Complexity Tracking
  row naming the simpler alternative that was rejected. `/speckit-analyze` treats a
  violated MUST as CRITICAL. A reviewer MUST NOT approve a PR that violates a MUST
  without such a recorded justification. At every `release/X.Y.0` cut the maintainer
  re-reads Principles I–VI against the milestone's merged PRs and files an issue for
  each gap in the next milestone.

**Version**: 2.5.1 | **Ratified**: 2026-09-02 | **Last Amended**: 2026-12-06
