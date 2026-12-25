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
- A plan for a decoder feature MUST state a throughput and peak-memory goal in its
  Technical Context and ship a `testing.B` benchmark over the largest corpus file that
  measures it. A regression against the recorded number MUST be justified in the PR.
- Decoders handle untrusted input. `gosec` stays enabled, and the allocation caps of this
  principle are exercised by a corrupt-length corpus file.

Rationale: Gatling's `simulation.log` is internal, undocumented and has already changed
once (text through 3.12.x, binary from 3.13.0); archives hold both. Refusing what we
cannot read and warning about what we have not verified is the only honest contract for
an external format, and streaming is what lets a multi-gigabyte log be reported on at all.

### III. Golden-Corpus Testing (NON-NEGOTIABLE)

- Every behavior change is driven by a test that failed first, run via the verified commands in
  `.specify/memory/tdd-profile.md`: a test exists and has been observed failing, for the right
  reason, before the code that makes it pass; failure output is recorded in
  `specs/<feature>/tdd/cycle-log.md`.
- Test tasks are not optional: `tasks.md` places each behavior's test task before its
  implementation task, and the implementation task is not started until the test is red.
- Tests are never weakened, skipped, deleted, or filtered out to reach green. When a test
  and the code disagree, `spec.md` decides which is wrong.
- Every acceptance criterion in `spec.md` has at least one acceptance test that exercises the
  real entry point.
- Refactoring happens only on a green suite while keeping behavior tests intact.
- Test strength is verified, not assumed: mutation testing on the changed files where a
  mutation tool exists, and a deliberate-mutant spot check where it does not.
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
- Real artefacts, not mocks: when a tool can produce the artefact, the test uses the
  artefact. Mocking is reserved for what no real integration path can reach.
- A corpus test that exercises the real entry point counts as an acceptance test of a
  criterion.
- Integration tests sit behind the `integration` build tag, use real tool artefacts or
  binaries, and MUST `t.Skip` with a reason when the tool is unavailable rather than
  fake it.
- The end-to-end run over the golden corpus (`go test -tags=integration`) MUST fail when
  it runs no test.
- The corpus probe's OpenNFR requirements document MUST validate against the published
  schema.
- Every `*_test.sh` under `scripts/` and `.githooks/` MUST pass.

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
  Adding or upgrading a dependency requires asking first.
- **No third-party module is pre-approved.** `github.com/caio/go-tdigest` was, for
  percentiles in a statistics package this module no longer has; with the arithmetic gone
  so is the reason. `go.mod` naming no requirement is the intended steady state, not an
  accident of the module being young.
- `go.mod` is dependency truth: `go mod tidy` MUST leave the tree unchanged, and `main`
  carries no `replace` directive.
- The module MUST pass `govulncheck`, run at a pinned version.
- The `toolchain` directive of `go.mod` names the Go release CI and the local gates run. It
  MUST be a release still receiving security fixes, and it is bumped in a dedicated PR at
  each `release/X.Y.0` cut or when a pinned tool demands it. A tool run through
  `go run pkg@version` names the Go it needs itself and MAY override `GOTOOLCHAIN` for its
  own step.
- `golangci-lint` is pinned in `.github/workflows/verify.yml` and upgraded only in a
  dedicated PR, together with any config change the upgrade requires.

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
- The `go` directive of `go.mod` (1.25) is the floor a consumer may build with; it is a
  compatibility promise, and raising it is recorded under Changed.
- Packages live at the repository root. `pkg/` is not used: moving to it would change every
  import path of a module three builds depend on.
- A release tag is never moved, and is never deleted once deployment starts; a version number
  is never reused.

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
- **Documentation-only comments:** Code comments MUST be used strictly for documentation
  attached to packages or declarations (public API docs, docstrings, generated or contract
  documentation) and mandatory tool directives (`// Deprecated:`, `//nolint:` with reason,
  `//go:`, `# shellcheck disable=`, action SHA version pins, or compiler-warning suppressions).
  Explanatory comments inside function, method, or test bodies — whether explaining what or
  why, or excusing hacks, workarounds, or unclear code — are FORBIDDEN: fix the underlying
  code or design so it is self-explanatory. Where code you change holds such a comment, remove
  it and rework the code it excuses.
- `golangci-lint` runs with `.golangci.yml` over every build configuration.
- This module is a library of packages, not a service.
- A `main` package lives with the thing it serves: the corpus stub sits under
  `testdata/corpus/gatling/simulation/stub/`, not under `cmd/`.

Rationale: a decoder library lives for years and is read far more often than it is
written. Predictable Go keeps review fast and lets downstream engineers debug through it.

### VII. Agent Skills

- Agents working here use the Go skills of `samber/cc-skills-golang` and
  `galaxio/galaxio-gatling`. Reading a skill MUST NOT become a build gate.
- Before writing code in the area named, the skill MUST be read: `golang-naming` when a
  change adds, renames or changes any exported identifier; `golang-error-handling` when it
  adds or changes an error, or a path that returns one; `golang-testing` when it adds or
  changes a test, which is every change; `golang-documentation` when it adds an exported
  identifier; `golang-structs-interfaces` when it adds an exported type, interface or method
  set.
- Where a skill and this constitution disagree, the constitution is followed and the
  disagreement is recorded in the feature's `research.md`.
- A skill never justifies a dependency, a layout change, a weakened gate or a lowered
  coverage floor. A skill that reaches for one of these, a third-party test library
  included, is making a proposal: Principles III–VI decide it on the case made for it in the
  feature's `research.md`, before it lands. A skill reached through an orchestrator such as
  `golang-how-to` is the same skill, and arriving that way is not that approval.
- Unavailability of a skill blocks nothing: the principles above say the same in less
  detail.

Rationale: a skill is versioned outside this repository, can drift, and may be absent for a
contributor. The gates enforce the outcomes; the skills are how a change is got right the
first time.

## Governance

- This constitution supersedes every other practice document in the repository; `AGENTS.md`
  MUST agree with it, and where the two conflict this document wins.
- It is changed by a pull request that the maintainer merges.
- Versioning: MAJOR — a principle is removed or redefined incompatibly; MINOR — a principle is
  added or materially expanded; PATCH — wording with no change of meaning.
- A plan's Constitution Check names only the principles the change touches. Each FAIL needs a
  Complexity Tracking row naming the simpler alternative that was rejected.

**Version**: 3.1.0 | **Ratified**: 2026-09-02 | **Last Amended**: 2026-12-25
