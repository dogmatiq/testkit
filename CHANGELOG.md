# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog], and this project adheres to
[Semantic Versioning].

<!-- references -->

[keep a changelog]: https://keepachangelog.com/en/1.0.0/
[semantic versioning]: https://semver.org/spec/v2.0.0.html
[bc]: https://github.com/dogmatiq/.github/blob/main/VERSIONING.md#changelogs

## [Unreleased]

### Added

- Added `InSingleTick()`, an option for `AdvanceTime()` that delivers every
  due deadline at the target time, which was the behavior of `AdvanceTime()`
  before this release.
- Added `engine.Engine.NextDeadline()`, which returns the time of the earliest
  pending deadline.

### Changed

- **[BC]** `AdvanceTime()` now steps through each deadline that is due before
  the target time, delivering each one at the time it was scheduled for.
  Previously, every due deadline was delivered at the target time, so the
  messages that its handler produced were stamped with the target time.
  Deadlines that are scheduled while handling another deadline are also
  delivered at their scheduled time, provided it is not after the target time.
- Deadlines that are scheduled for the same time are now delivered in the
  order they were scheduled.

- The message diff in test reports now compares the messages line by line, and
  then compares each changed line word by word. Identifiers, words and numbers
  are shown as whole values instead of as interleaved fragments, and a change
  never spans more than one line.

## [0.26.0] - 2026-11-19

### Added

- Added new options for `CommandValidationScope()`, `EventValidationScope()` and
  `DeadlineValidationScope()`:
  - `WithIsNew()`
  - `WithExecutedAt()`
  - `WithRecordedAt()`
  - `WithScheduledAt()`
  - `WithScheduledFor()`

### Changed

- `ExecuteCommand()` and `RecordEvent()` no longer validate their message when
  they are called. The engine validates messages that it dispatches, so an
  invalid message now causes a panic when the action is performed, instead of
  when it is created. The engine validates using the test's virtual time, which
  `AdvanceTime()` changes.
- `ToExecuteCommand()` and `ToRecordEvent()` no longer validate their message
  when they are called, because the test's virtual time isn't known at that
  point. The engine validates every message that it produces, so validating the
  expected message as well adds little.

> [!WARNING]
> The test report no longer says when the message passed to
> `ToExecuteCommand()` or `ToRecordEvent()` is invalid. If the expectation isn't
> met, an invalid message in a test can look like the application producing the
> wrong message.

### Fixed

- Calling a method of a validation scope no longer panics. This affects the
  scopes that the test engine passes to `Validate()`, and those returned by
  `CommandValidationScope()`, `EventValidationScope()` and
  `DeadlineValidationScope()`.

## [0.25.1] - 2026-11-13

### Fixed

- The test engine no longer begins a process instance until the handler
  mutates the process root, executes a command or schedules a deadline.

## [0.25.0] - 2026-11-13

### Added

- The test engine now implements `MessageID()` on each handler scope, as
  required by Dogma v0.26.0.

### Changed

- **[BC]** Updated to Dogma v0.26.0.
- **[BC]** Updated to enginekit v0.32.0.
- **[BC]** The `MessageID`, `CausationID`, `CorrelationID` and
  `EventStreamID` fields of `envelope.Envelope`, and the ID parameters of the
  envelope constructors, are now `uuid.UUID`.
- The test engine now gives each message a random version 4 UUID as its ID,
  instead of a sequential number. The test log shows the first 8 hexadecimal
  digits of each ID.

### Removed

- **[BC]** Removed `envelope.MessageIDGenerator`.

## [0.24.1] - 2026-11-23

> [!NOTE]
> This hotfix was released after testkit v0.26.0 for users who can't yet update
> to Dogma v0.26.0. It backports the changes of testkit v0.26.0 to the Dogma
> v0.25.0 line.

### Added

- Added new options for `CommandValidationScope()`, `EventValidationScope()` and
  `DeadlineValidationScope()`:
  - `WithIsNew()`
  - `WithExecutedAt()`
  - `WithRecordedAt()`
  - `WithScheduledAt()`
  - `WithScheduledFor()`

### Changed

- `ExecuteCommand()` and `RecordEvent()` no longer validate their message when
  they are called. The engine validates messages that it dispatches, so an
  invalid message now causes a panic when the action is performed, instead of
  when it is created. The engine validates using the test's virtual time, which
  `AdvanceTime()` changes.
- `ToExecuteCommand()` and `ToRecordEvent()` no longer validate their message
  when they are called, because the test's virtual time isn't known at that
  point. The engine validates every message that it produces, so validating the
  expected message as well adds little.

> [!WARNING]
> The test report no longer says when the message passed to
> `ToExecuteCommand()` or `ToRecordEvent()` is invalid. If the expectation isn't
> met, an invalid message in a test can look like the application producing the
> wrong message.

### Fixed

- Calling a method of a validation scope no longer panics. This affects the
  scopes that the test engine passes to `Validate()`, and those returned by
  `CommandValidationScope()`, `EventValidationScope()` and
  `DeadlineValidationScope()`.

## [0.24.0] - 2026-11-02

### Changed

- **[BC]** Updated minimum Go version to v1.27.
- **[BC]** Updated to enginekit v0.29.0. Projects that use testkit with runkit
  must also update runkit to a version that uses enginekit v0.29.0 or later.

## [0.23.0] - 2026-10-28

### Added

- Added `fact.DispatchCycleSkipped`, which the engine emits in place of
  `fact.DispatchCycleBegun` when a dispatched message can not be routed to any
  handler. Its `Reason` is either `fact.UnroutedMessageType` or
  `fact.OutboundOnlyMessageType`.

### Changed

- **[BC]** `engine.Engine.Dispatch()` and `engine.CommandExecutor` now return
  an error, instead of panicking, when the message type is not handled by any
  handler.
- `Test.Expect()` now logs the expectation's test report before failing the
  test when the action returns an error. For a message that is not handled by
  any handler, the report explains why and suggests the route to add.
- Bumped Dapper to v0.7.0. Protobuf messages that use the "opaque" API are now
  rendered in test reports using their field names, without the `xxx_hidden_`
  prefix.

### Fixed

- `ExecuteCommand()` and `RecordEvent()` no longer cause an engine panic when
  the message type only appears in outbound routes, such as a command that a
  process executes but that no aggregate or integration handles.
- Fixed the panic message produced by `ExecuteCommand()` when passed an invalid
  command, which incorrectly referred to `ToRecordEvent()`.
- Fixed a panic in `Test.Expect()` when a value passed to `Test.Annotate()` has
  the same type as a hidden field of a protobuf message that uses the "opaque"
  API.

## [0.22.2] - 2026-10-01

### Changed

- Removed the dependency on the deprecated `dogmatiq/cosyne` library.

## [0.22.1] - 2026-09-17

### Fixed

- Fixed the wording of the direct aggregate/process root modification panic
  messages, which referred to `RecordEvent()`/`Mutate()` even when the handler
  had called those methods; they now correctly say the modification occurred
  outside of `ApplyEvent()`/`Mutate()`.

## [0.22.0] - 2026-06-21

### Added

- Added detection of direct aggregate root modification outside of
  `AggregateRoot.ApplyEvent()`.
- Added detection of direct process root modification outside of
  `ProcessScope.Mutate()`.
- Added detection of non-deterministic `ProcessScope.Mutate()` callbacks.

### Changed

- **[BC]** Bumped Dogma to v0.25.0 (timeout-to-deadline rename,
  `ProcessScope.Mutate()` support).
- **[BC]** Renamed `TimeoutValidationScope()` to `DeadlineValidationScope()`.
- **[BC]** Renamed `TimeoutValidationScopeOption` to
  `DeadlineValidationScopeOption`.
- **[BC]** Renamed `fact.TimeoutScheduledByProcess` to
  `fact.DeadlineScheduledByProcess`.
- **[BC]** Renamed `fact.ProcessTimeoutRoutedToEndedInstance` to
  `fact.ProcessDeadlineRoutedToEndedInstance`.
- **[BC]** Renamed `Envelope.NewTimeout()` to `Envelope.NewDeadline()`.
- `DefaultMessageComparator()` now considers function values with the same
  definition site to be equal.

## [0.21.1] - 2026-04-29

### Changed

- Bumped Dogma to v0.23.0 (generic handler interfaces).
- Bumped Go to v1.26.

## [0.21.0] - 2026-04-25

### Added

- `fact.Logger` now includes the aggregate or process instance description in
  log output, when provided by the handler's root implementation.
- Added `Ended bool` field to `fact.MessageLoggedByProcess`.

### Changed

- Bumped Dogma to v0.22.0.
- **[BC]** Removed unused `fact.ProcessInstanceEndingReverted`.

## [0.20.1] - 2026-04-06

### Added

- Added support for `dogma.WithIdempotencyKey()`.
- Added support for `dogma.WithEventObserver()`.

### Changed

- **[BC]** Updated `CommandExecutorInterceptor` to receive `[]dogma.ExecuteCommandOption`.
- Bumped Dogma to v0.20.0.

## [0.20.0] - 2025-12-17

- **[BC]** Bumped Dogma to v0.19.0.

## [0.19.0] - 2025-09-14

### Changed

- **[BC]** Bumped Dogma to v0.16.0.
- Use `enginekit/config` instead of `configkit`.

## [0.18.1] - 2024-10-05

### Changed

- Use `enginekit/message` instead of `configkit/message`.
- It is no longer possible to (mis-)use a single message type as both a pointer
  and a non-pointer. If a type implements `dogma.Command`, `dogma.Event`, or
  `dogma.Timeout` using pointer receivers then a pointer type must be used;
  otherwise, a non-pointer type must be used.

## [0.18.0] - 2024-10-03

### Added

- Added `Not()` expectation, which negates a single expectation. `Not()` is
  functionally equivalent to using `NoneOf()` with a single argument, but
  produces more intuitive test reports.
- Added `CommandValidationScope()`, `EventValidationScope()`, and
  `TimeoutValidationScope()` to help when testing message validation logic.

## [0.17.2] - 2024-09-25

### Fixed

- Fix argument type of `ToRecordEvent()` and `ToRecordEventOfType()`.

## [0.17.1] - 2024-09-25

### Fixed

- Fixed issue that caused an empty `SUGGESTIONS` section to be printed on test
  reports in some circumstances.
- `ToExecuteCommandMatching()`, `ToOnlyExecuteCommandsMatching()`,
  `ToRecordEventMatching()` and `ToOnlyRecordEventsMatching()` now properly
  report impossible assertions when the predicate's argument type is not a
  recognized message.

## [0.17.0] - 2024-08-21

### Added

- Added `ReportGenerationContext` to hold information required when generating
  test reports.
- Added `Test.Annotate()` to add human-readable annotations to values within
  test reports.

### Changed

- **[BC]** Changed `Predicate.Report()` to accept a `ReportGenerationContext`
  instead of individual arguments.

## [0.16.0] - 2024-08-17

### Changed

- Bumped Dogma to v0.14.0, which involved removing any calls to the
  `TimeoutHint()` method on the handler interfaces, which has been removed.
- `ToExecuteCommandMatching()` and `ToRecordEventMatching()` now accept
  predicate functions with a more specific argument type than `dogma.Command`
  and `dogma.Event`, respectively. Any message that does not match the argument
  type of the predicate is ignored.
- `ToOnlyExecuteCommandsMatching()` and `ToOnlyRecordEventsMatching()` now
  accept predicate functions with a more specific argument type than
  `dogma.Command` and `dogma.Event`, respectively. Any message that does not
  match the argument type of the predicate is considered a failure.

### Fixed

- Fixed poor wording of `ToOnlyExecuteCommandsMatching()` and
  `ToOnlyRecordEventsMatching()` failure reports when no messages were matched.
- Fixed a few swapped references to `dogma.Command` and `dogma.Event` which were
  aliases preior to Dogma v0.14.0.

## [0.15.4] - 2024-08-16

### Added

- Added `ToExecuteCommandType[T]()` and `ToRecordEventType[T]()` expectations.

### Deprecated

- Marked `ToExecuteCommandOfType()` and `ToRecordEventOfType()` as deprecated.
  These functions will be removed in a future release; use the new generic
  versions instead.

## [0.15.3] - 2024-08-16

### Changed

- Use `dogma.Command`, `Event` and `Timeout` interfaces instead of
  `dogma.Message` where appropriate.

### Fixed

- Supress rendering of explanation and suggestions in test reports when a failed
  expectation is negated by `NoneOf()` (thanks [@sameaste92]).

## [0.15.2] - 2024-07-24

### Fixed

- Fixed log messages about disabled handlers to properly indicate why they are
  disabled.

## [0.15.1] - 2024-07-16

### Added

- Added support for `Disable()` method in `dogmatiq/dogma` v0.13.1.

## [0.15.0] - 2024-03-26

### Added

- Added `Test.EnableHandlersLike()` and `DisableHandlersLike()`, which
  enable/disable any handler with a name matches at least one of a given set of
  regular expressions.

### Changed

- **[BC]** `Test.EnableHandlers()` and `DisableHandlers()` will now panic when
  called with names of handlers that do not exist.

## [0.14.0] - 2024-03-26

This release updates the `testkit` implementation to adhere to Dogma v0.13.0
interfaces.

### Removed

- **[BC]** Removed `Test.EventRecorder()`.
- **[BC]** Removed `EventRecorder`.
- **[BC]** Removed `EventRecorderInterceptor` and `InterceptEventRecorder()`.
- **[BC]** Removed `engine.EventRecorder`.
- **[BC]** Removed `ActionScope.EventRecorder`.

## [0.13.12] - 2024-03-05

### Changed

- Improved wording of "empty instance ID" error message.

### Fixed

- Fixed issue that caused internal/mangled names of anonymous functions to be
  rendered in test reports on some platforms.

## [0.13.11] - 2023-04-09

This release updates the `testkit` implementation to adhere to Dogma v0.12.0
interfaces.

## [0.13.10] - 2023-03-27

### Added

- Added `MessageDescription` method to internal test messages in preparation for
  it becoming mandatory.

## [0.13.9] - 2023-01-06

### Changed

- Bumped `dogmatiq/linger` to v1.0.0

## [0.13.8] - 2022-08-07

### Changed

- Bumped `dogmatiq/dogma` to v0.4.4 to gain support for `dapper.Stringer`

## [0.13.7] - 2022-01-24

### Fixed

- Fix malformed panic message in `engine.CommandExecutor` and `EventRecorder` when passed an unrecognized message

## [0.13.6] - 2021-04-28

### Fixed

- Fix issue rendering Protocol Buffers diffs by upgrading to `dogmatiq/dapper` v0.4.3

## [0.13.5] - 2021-04-26

### Added

- Add `InterceptCommandExecutor()` and `InterceptEventRecorder()` options
- Add functional options to `Call()`, see `CallOption`

## [0.13.4] - 2021-04-22

### Changed

- Hide unexported struct fields in message diffs

## [0.13.3] - 2021-04-22

### Added

- Add `WithMessageComparator()` for specifying custom message comparison behavior within a test
- Add `DefaultMessageComparator()`, the default comparator, with support for protocol buffers messages

## [0.13.2] - 2021-04-16

### Added

- Add `ToOnlyExecuteCommandsMatching()` and `ToOnlyRecordEventsMatching()` expectations

## [0.13.1] - 2021-04-13

### Added

- Add `ToExecuteCommandMatching()` and `ToRecordEventMatching()` expectations
- Add `ToRepeatedly()` expectation

## [0.13.0] - 2021-03-01

### Changed

- **[BC]** Updated to Dogma to v0.11.0

## [0.12.0] - 2020-12-20

This release includes several changes to the underlying action and expectation
systems, some of which are not backwards compatable. Tests written using v0.11.0
should continue to work without modification.

### Added

- **[BC]** Add `PredicateOptions` to `PredicateScope`
- **[BC]** Add `Action.Location()` method

### Changed

- **[BC]** Renamed `Action.Apply()` to `Do()`
- `Test.Expect()` now returns the `Test`, allowing chained calls

### Removed

- **[BC]** Removed the `PredicateOptions` parameter from `Expectation.Predicate()`

## [0.11.0] - 2020-11-27

This release includes extensive changes to the testing API. It formalizes the
concepts of "actions" and "expectations" with the goal of a more consistent API
and a greater level of extensibility.

Despite the large number of backwards incompatible changes it is relatively
simple to migrate existing tests to the new API. Please see the [migration
guide][0.11.0 migration guide] for detailed instructions.

### Testing API

#### Added

- Add `Begin()` and `BeginContext()` functions, used to start a new `Test`
- Add `ExecuteCommand()`, `RecordEvent()`, `AdvanceTime()` and `Call()` functions
- Add `Expect()` method to `Test`
- Add `EnableHandlers()` and `DisableHandlers()` methods to `Test`
- Add `TimeAdjuster` interface, for use with `AdvanceTime()`
- Add `Action` and `ActionScope` types
- Add `Expectation`, `Predicate`, `PredicateScope` and `PredicateOptions` types
- **[BC]** Add `Failed()`, `Fatal()` and `Helper()` to the `TestingT` interface

#### Changed

- **[BC]** `Test.Prepare()` now accepts `...Action` (previously `...dogma.Message`)
- **[BC]** The function passed to `Call()` no longer returns an `error`
- **[BC]** Rename `WithStartTime()` to `StartTimeAt()`
- **[BC]** Rename `WithOperationOptions()` to `WithUnsafeOperationOptions()`
- **[BC]** Move `assert.AllOf()`, `AnyOf()` and `NoneOf()` to the `testkit` package
- **[BC]** Move `assert.Should()`, to `testkit.ToSatisfy()`
- **[BC]** Move `assert.CommandExecuted()`, to `testkit.ToExecuteCommand()`
- **[BC]** Move `assert.CommandTypeExecuted()`, to `testkit.ToExecuteCommandOfType()`
- **[BC]** Move `assert.EventExecuted()`, to `testkit.ToRecordEvent()`
- **[BC]** Move `assert.EventTypeExecuted()`, to `testkit.ToRecordEventOfType()`

#### Removed

- **[BC]** Remove the `Runner` type and `New()` which constructed it
- **[BC]** Remove `ExecuteCommand()`, `RecordEvent()`, `AdvanceTime()` and `Call()` methods from `Test`
- **[BC]** Remove `TimeAdvancer` function (replaced with `TimeAdjustment` interface)
- **[BC]** Remove `WithEngineOptions()`
- **[BC]** Remove the `assert` package
- **[BC]** Remove the `compare` package
- **[BC]** Remove the `render` package

### Engine

#### Added

- Add `EnableHandler()` operation option

#### Changed

- **[BC]** `engine.New()` and `MustNew()` now require a `configkit.RichApplication`
- **[BC]** Moved the `engine/fact` package to `fact`
- **[BC]** Moved the `engine/envelope` package to `envelope`

#### Removed

- **[BC]** Remove the `engine/controller` package

#### Fixed

- `Engine.Tick()` now properly ignores disabled handlers

## [0.10.0] - 2020-11-16

### Changed

- **[BC]** Updated to Dogma to v0.10.0

### Added

- Add support for projection compaction

### Fixed

- Fix issue where engine operation options were not taking precedence over test options

## [0.9.0] - 2020-11-06

### Changed

- **[BC]** Updated to Dogma to v0.9.0

## [0.8.1] - 2020-11-04

### Added

- Add `engine.MustNew()`

## [0.8.0] - 2020-11-03

### Changed

- **[BC]** Remove aggregate `Create()` and `Exists()` methods (complies with Dogma v0.8.0)

## [0.7.0] - 2020-11-02

### Added

- Add `Test.AdvanceTime()`, `ByDuration()` and `ToTime()`
- Add `Test.Call()`
- Add `assert.Nothing`
- Add `engine.CommandExecutor`
- Add `engine.EventRecorder`
- **[BC]** Add `op` parameter to `assert.Assertion.Begin()`

### Removed

- **[BC]** Remove `Test.AdvanceTimeTo()` and `AdvanceTimeBy()`
- **[BC]** Remove `verbose` parameter `assert.Assertion.BuildReport()`
- **[BC]** Remove `RunnerVerbose()` and `Verbose()` options
- **[BC]** Remove `Engine.ExecuteCommand()` and `RecordEvent()`

### Changed

- The `-v` (verbose) option to `go test` no longer affects testkit's behavior, full logs are always rendered

## [0.6.2] - 2020-10-19

### Changed

- `Test.AdvanceTimeBy()` and `AdvanceTimeTo()` can now be called without making any assertions by passing a `nil` assertion

## [0.6.1] - 2020-10-19

## Added

- Add `Exists()` and `HasBegun()` methods to aggregate & process scopes

## [0.6.0] - 2020-06-12

## Changed

- **[BC]** Renamed `T` to `TestingT`, to avoid conflicts with `*testing.T` when dot-importing
- **[BC]** Renamed `assert.T` to `S`, to avoid conflicts with `*testing.T` when dot-importing

## [0.5.0] - 2020-06-11

## Added

- **[BC]** Add `assert.Assertion.End()`
- Add `engine.Run()` and `RunTimeScaled()`
- `engine.Engine` now protects its internal state with a mutex, allowing concurrent use

## Changed

- **[BC]** `assert.Should()` now provides an `assert.T` to the user instead of checking the `error` return value
- **[BC]** Rename `assert.Assertion.Prepare()` to `Begin()`
- **[BC]** Add `verbose` parameter to `assert.Assertion.BuildReport()`

## [0.4.0] - 2020-02-04

### Added

- Add `assert.Should()` for specifying user-defined assertions

### Changed

- **[BC]** Switched from `enginekit` to `configkit` for application configurations
- **[BC]** Flatten fields from `Envelope.Correlation` directly into `Envelope`
- Test logs and assertion reports now display the file and line number of the test operation

### Removed

- **[BC]** Removed the `assert.CompositeAssertion` type
- **[BC]** Removed the `assert.MessageAssertion` type
- **[BC]** Removed the `assert.MessageTypeAssertion` type

### Fixed

- `assert.CommandExecuted()` now renders the correct suggestions when it fails due to mismatched message role

## [0.3.0] - 2019-10-31

### Changed

- Updated EngineKit to v0.8.0

## [0.2.0] - 2019-10-21

### Changed

- **[BC]** Rename `StartTime()` option to `WithStartTime()` for consistency

## [0.1.1] - 2019-10-18

### Added

- Add `StartTime()` test option to configure the initial time of the test clock

## [0.1.0] - 2019-08-01

- Initial release

<!-- references -->

[unreleased]: https://github.com/dogmatiq/testkit
[0.1.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.1.0
[0.1.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.1.1
[0.2.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.2.0
[0.3.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.3.0
[0.4.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.4.0
[0.5.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.5.0
[0.6.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.6.0
[0.6.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.6.1
[0.6.2]: https://github.com/dogmatiq/testkit/releases/tag/v0.6.2
[0.7.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.7.0
[0.8.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.8.0
[0.8.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.8.1
[0.9.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.9.0
[0.10.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.10.0
[0.11.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.11.0
[0.11.0 migration guide]: https://github.com/dogmatiq/testkit/blob/main/docs/MIGRATING-v0.11.0.md
[0.12.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.12.0
[0.13.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.0
[0.13.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.1
[0.13.2]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.2
[0.13.3]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.3
[0.13.4]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.4
[0.13.5]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.5
[0.13.6]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.6
[0.13.7]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.7
[0.13.8]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.8
[0.13.9]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.9
[0.13.10]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.10
[0.13.11]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.11
[0.13.12]: https://github.com/dogmatiq/testkit/releases/tag/v0.13.12
[0.14.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.14.0
[0.15.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.15.0
[0.15.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.15.1
[0.15.2]: https://github.com/dogmatiq/testkit/releases/tag/v0.15.2
[0.15.3]: https://github.com/dogmatiq/testkit/releases/tag/v0.15.3
[0.15.4]: https://github.com/dogmatiq/testkit/releases/tag/v0.15.4
[0.16.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.16.0
[0.17.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.17.0
[0.17.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.17.1
[0.17.2]: https://github.com/dogmatiq/testkit/releases/tag/v0.17.2
[0.18.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.18.0
[0.18.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.18.1
[0.19.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.19.0
[0.20.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.20.0
[0.20.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.20.1
[0.21.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.21.0
[0.21.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.21.1
[0.22.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.22.0
[0.22.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.22.1
[0.22.2]: https://github.com/dogmatiq/testkit/releases/tag/v0.22.2
[0.23.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.23.0
[0.24.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.24.0
[0.24.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.24.1
[0.25.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.25.0
[0.25.1]: https://github.com/dogmatiq/testkit/releases/tag/v0.25.1
[0.26.0]: https://github.com/dogmatiq/testkit/releases/tag/v0.26.0

<!-- contributors -->

[@sameaste92]: https://github.com/sameaste92

<!-- version template
## [0.0.1] - YYYY-MM-DD

### Added
### Changed
### Deprecated
### Removed
### Fixed
### Security
-->
