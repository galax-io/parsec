# Canonical result model (`model`)

Package `github.com/galax-io/parsec/model` defines the tool-agnostic load-test result model ([pkg.go.dev](https://pkg.go.dev/github.com/galax-io/parsec/model)).

**Boundary:** `model` exports no statistics — no count, mean, percentile, response-time range, or per-interval series. It provides the canonical records and folding definitions (`Position`, `Bounds`, `Outcome`, `Capabilities`) from which consumers (`galaxio-cli`, `comet`, backend) compute metrics.

## `Run` and `Item` stream

`Run` holds fixed-size run metadata (`ID`, `Name`, `Description`, `Start` in UTC, `Tool`, `ToolVersion`, `Capabilities`, `Warnings`, and preamble `Assertions []string`). Streaming events arrive as `Item` values discriminated by `ItemKind`:

| `ItemKind` | `String()` | Active `Item` field | Meaning |
|---|---|---|---|
| `ItemUnknown` | `"unknown"` | None | Zero value; never produced by an adapter |
| `ItemSample` | `"sample"` | `Item.Sample` (`Sample`) | One recorded operation/request |
| `ItemGroup` | `"group"` | `Item.Group` (`GroupSample`) | One closing group traversal |
| `ItemUser` | `"user"` | `Item.User` (`UserEvent`) | Virtual user `UserStart` (`"start"`) or `UserEnd` (`"end"`) |
| `ItemError` | `"error"` | `Item.Error` (`RunError`) | Run-level error outside any sample |
| `ItemAssertion` | `"assertion"` | `Item.Assertion` (`string`) | Opaque assertion payload emitted in the event stream |

## Absence semantics

Three mechanisms represent missing data without substituting zeroes or guesses:

| Mechanism | Scope | API | Rule |
|---|---|---|---|
| `Capabilities` | Entire source/tool | `NewCapabilities(provided ...Field)`, `Provides(f)`, `Absent()` | Zero value provides nothing; `FieldUnknown` and out-of-range fields are ignored |
| `Opt[T comparable]` | Single record field | `Some(v)`, `Get() (T, bool)`, `IsSet() bool` | Zero value is unset; distinct from a measured zero (e.g., `0` bytes or `0s` duration) |
| `time.Time` | Timestamp fields (`Run.Start`, `Sample.Start`, `GroupSample.Start`, `UserEvent.At`, `RunError.At`) | `t.IsZero()` | Unresolvable or absent instants are the zero `time.Time` (recorded instants are `>= 1970-01-01T00:00:00Z`) |

## Fields and Gatling capabilities

`FieldsKnown()` returns all 15 known `Field` constants in ascending order. Both `gatling/text.Capabilities()` and `gatling/binary.Capabilities()` declare the identical set:

| `Field` constant | `String()` | OpenNFR mapping | Provided by Gatling codecs |
|---|---|---|---|
| `FieldSampleDuration` | `"sample duration"` | `loadtest.request.duration` | Yes |
| `FieldSampleScenario` | `"sample scenario"` | — | No |
| `FieldSampleResponseCode` | `"sample response code"` | — | No |
| `FieldSampleBytesSent` | `"sample bytes sent"` | — | No |
| `FieldSampleBytesReceived` | `"sample bytes received"` | — | No |
| `FieldSampleFailureType` | `"sample failure type"` | — | No |
| `FieldSampleUserIdentity` | `"sample user identity"` | — | No |
| `FieldGroupDuration` | `"group duration"` | `loadtest.group.duration` | Yes |
| `FieldGroupCumulatedDuration` | `"group cumulated duration"` | `loadtest.group.cumulated_duration` | Yes |
| `FieldGroupOutcome` | `"group outcome"` | — | Yes |
| `FieldConnectTiming` | `"connect timing"` | — | No |
| `FieldDNSTiming` | `"dns timing"` | — | No |
| `FieldTLSTiming` | `"tls timing"` | — | No |
| `FieldRequirements` | `"requirements"` | — | No |
| `FieldIntervalSeries` | `"interval series"` | — | No |

`FieldUnknown` (`"unknown"`) is the zero value and is never included in `FieldsKnown()` or `Capabilities.Absent()`.

## Outcomes, failures, and groups

- **`Outcome`**: `OutcomeUnknown` (`"unknown"`, never produced by an adapter), `OutcomeSuccess` (`"success"`), `OutcomeFailure` (`"failure"`). Never inferred from other fields.
- **`Sample.Failure`**: `Some(Failure{Type, Message})` if and only if `Sample.Outcome == OutcomeFailure`. For Gatling, `Failure.Type` is always `""` and `FieldSampleFailureType` is absent.
- **`Sample.Groups` / `Sample.Name`**: correspond to OpenNFR `loadtest.group.name` and `loadtest.request.name`.
- **`GroupSample`**: `Duration` is wall-clock elapsed time across the traversal (including pauses); `CumulatedDuration` is the sum of enclosed request durations (excluding pauses); `Outcome` is the group's own recorded outcome, independent of enclosed samples.

### Enum formatting

All 11 exported enums across `model`, `gatling`, and `gatling/run` follow one rule:

- Zero value renders as `"unknown"`.
- Known values render as their named strings.
- Any out-of-range numeric value renders as `<TypeName>(<N>)` (for example, `Outcome(200)` or `Field(60000)`).

## Folding primitives

### `Position`

`Position` is a comparable map key constructed via `NewSamplePosition(groups, name)`, `NewGroupPosition(groups)`, `Sample.Position()`, or `GroupSample.Position()`.

- **Independence:** Calling `Position()` copies group and name segments into a length-prefixed internal key; it remains valid across `Next()` calls without copying `Groups`.
- **Distinctness:** `PositionSample` and `PositionGroup` never compare equal even when the group path matches `groups + [name]`.
- **Rendering:** `Position.String()` joins segments with `" / "` and appends `" [group]"` for `PositionGroup` (or `""` for the zero `Position`).

### `Bounds`

`Bounds` tracks run start and end across a single pass of `Bounds.Extend(&item)`:

| `ItemKind` | Effect on `Bounds.Start()` | Effect on `Bounds.End()` |
|---|---|---|
| `ItemSample` | Earliest `Sample.Start` | Latest `Sample.Start + Sample.Duration` (or `Sample.Start` if `Duration` is unset or negative) |
| `ItemGroup` | Earliest `Group.Start` | Latest `Group.Start + Group.Duration` (or `Group.Start` if `Duration` is unset or negative); `CumulatedDuration` is ignored |
| `ItemUser` (`UserStart`) | Earliest `User.At` | Latest `User.At` |
| `ItemUser` (`UserEnd`) | No effect | Latest `User.At` |
| `ItemError`, `ItemAssertion`, `ItemUnknown` | No effect | No effect |

If any counted `ItemSample`, `ItemGroup`, or `ItemUser` has a zero timestamp (`IsZero()`), `Bounds` marks the run unplaced and both `Bounds.Start()` and `Bounds.End()` return `(time.Time{}, false)`.

## Reader interface and ending marks

- **`RunReader`**: tool-agnostic streaming interface with `Run() Run` and `Next() (Item, error)` (implemented by `simlog.RunReader`, `text.RunReader`, and `binary.RunReader`).
- **`ErrTruncated`**, **`ErrDamaged`**: sentinel marks tested with `errors.Is` to distinguish truncation and damage from `io.EOF` (clean end) and source failures.

See [Packages and public API](packages-and-api.md#reading-a-run) and [Terminal read states](packages-and-api.md#terminal-read-states) for the full `Run()` completeness, concurrency, slice-aliasing, and error contracts.
