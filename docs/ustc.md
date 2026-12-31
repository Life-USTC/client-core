# Shared USTC logic PRD and roadmap

For current development, see [Go version selection](../README.md#choose-a-go-version)
and [iOS adapter checks](../README.md#check-the-ios-adapter).
[Core #33](https://github.com/Life-USTC/client-core/pull/33) retired the
root Swift package. [iOS #200](https://github.com/Life-USTC/Life-USTC/pull/200)
carries the app-owned adapter and XCFramework build. See
[graduate course matching](ustc-static.md#match-on-the-device) for the
current public index and private enrollment boundary.

The rest of this roadmap records the original scope and delivery of
[Task #12](https://github.com/Life-USTC/client-core/issues/12). CLI imported
the typed `ustc` Go package. iOS used the same implementation through the
mobile binding, XCFramework and `LifeClientCore` Swift package.

The outcome is one maintained implementation of the university-specific request
and response rules used by both clients. Each slice must replace a real
production call path in both clients before it is accepted. A package, bridge or
passing fixture suite without those consumers does not complete the outcome.

## Existing capabilities and boundaries

CLI already offers `workspace school` for undergraduate and graduate semesters,
curriculum, exams, scores and homework, plus synchronization to Life@USTC.
Moving this code is extraction, not a new CLI feature. iOS has undergraduate
curriculum, exams, scores and Blackboard homework; its graduate path currently
imports curriculum only. Bringing graduate exams, scores or homework to iOS is
an additional product capability and needs its own acceptance.

| Owner | Responsibilities |
| --- | --- |
| `ustc` | University endpoint selection, request construction, response decoding and shared data projections as each slice migrates |
| CLI | Commands, configuration and `.env` credentials, HTTP/session ownership, output, semester-selection policy and server synchronization |
| iOS | WebKit login, Keychain, URLSession/cookies, user-selected extra courses, SwiftData, SwiftUI and Apple lifecycle |
| Server | Life@USTC OAuth, permissions, canonical records and persisted mutations |

University CAS and Life@USTC server OAuth are separate authentication systems.
The native CAS client submits username/password forms with device fingerprint
and risk fields when declared by the page, performs the current anti-bot
collection and SHA-256/PBKDF2/scrypt/Argon2id proof-of-work protocols, and can
complete OTP verification over HTTP. Interactive CAPTCHA tokens or payloads are
supplied by the caller. Canvas/WebGL values that cannot be measured without a
browser use the school script's documented fallback values.

The iOS `USTC*Service` classes initially had fixture tests but no production
callers. Actual imports lived in `Schools/USTC/Helpers`. Migration must reach
those helpers, reusing the existing service where it provides the needed native
transport, and remove the duplicated request/decoding logic in the same change.

## First slice: undergraduate course table

Tracked by [core #13](https://github.com/Life-USTC/client-core/issues/13),
[CLI #98](https://github.com/Life-USTC/cli/issues/98) and
[iOS #130](https://github.com/Life-USTC/Life-USTC/issues/130).

The shared functions cover:

- The JW course-table page URL and the selected-semester `get-data` URL.
- Extracting the numeric student identifier from `/course-table/<id>` or
  `/course-table/info/<id>` in the final redirect URL.
- Decoding selected lesson identifiers and any embedded curriculum details.

`ParseCourseTable` preserves the CLI's established response selection:
nonempty `studentTableVm` fields take priority, followed by top-level fields.
When neither contains lesson details, `lessonId2Lesson` supplies matching
details in sorted identifier order. Identifiers are returned sorted and unique.
The map lookup retains the existing duplicate detail entries when the source
contains repeated identifiers. List-provided detail order is unchanged.

The result preserves lesson, embedded course, teacher and localized schedule
fields needed by the CLI's existing curriculum projection. It does not replace
the iOS static course/lecture feed with the CLI's shorter schedule text.

An empty or missing identifier list produces an empty table. CLI retains its
existing no-lesson error and semester-search behavior; iOS can still import
user-selected extra courses. Response decoding errors remain errors through the
compiled Apple binding. The package performs no network or credential access.

The two production paths are CLI `fetchStudentID` / `fetchCurrentCourseTable`
and iOS `updateUnderGraduateCurriculum`, through `USTCAASService`. Swift converts
its string semester identifier to an integer at the adapter. The mobile bridge
exposes the identifier collection currently needed by iOS; it does not add an
unused parallel Swift model for the embedded CLI lesson details.

## Delivery sequence

### Delivered consumer integration

All five extraction slices below now have released core implementations and
production consumers. The Go clients use `v0.8.0`; iOS adopted the matching Apple
distribution in [iOS #136](https://github.com/Life-USTC/Life-USTC/pull/136), merged
on October 28, 2026.

| Slice | Core source / Apple distribution | CLI consumer | iOS consumer |
| --- | --- | --- | --- |
| Undergraduate course table | #14 / #17 | Life-USTC/cli#101 | Life-USTC/Life-USTC#136 |
| Undergraduate catalog, scores and exams | #18, #22 / #20, #23 | Life-USTC/cli#102, Life-USTC/cli#104 | Life-USTC/Life-USTC#136 |
| Blackboard homework | #18 / #20 | Life-USTC/cli#102 | Life-USTC/Life-USTC#136 |
| Graduate YJS1 and static/app curriculum | #22 / #23 | Life-USTC/cli#104 | Life-USTC/Life-USTC#136 |
| CAS and service protocols | #24 / #25 | Life-USTC/cli#106 | Life-USTC/Life-USTC#136 |

The iOS PR records passing native tests, all 93 required server-journey captures,
standard screenshots and an IPA build at its reviewed head. Its merge completes
the previously pending consumer integration. Production OAuth and TestFlight
acceptance remain tracked separately in iOS #100 and #107; fixture tests and a
signed build do not establish either interactive acceptance. The parser-profile
differences documented below remain intentional and have not been resolved by
live university response evidence.

### Extraction scope

1. **Undergraduate course table in both clients.** Ship this slice and the
   versioned framework, preserving the existing static lecture import and CLI
   curriculum output. Keep the parent Task open.
2. **Undergraduate catalog, scores and exams.** Establish representative,
   redacted response fixtures before unifying differing schemas. Extract their
   request and decoding rules, then replace each actual consumer.
   The [catalog extraction](ustc-catalog.md) preserves CLI metadata decoding
   and direct-array versus paginated lesson responses.
3. **Blackboard homework.** Reconcile the CLI calendars/events and course/grade
   association path with the iOS selected-calendar-events path. Adding statuses
   or new course associations to iOS requires observable acceptance alongside
   the extraction; server synchronization remains a client use case.
   The [Blackboard extraction](ustc-blackboard.md) preserves the existing
   endpoint-specific responses and does not add those iOS capabilities.
4. **Graduate YJS1.** Move the existing CLI requests and projections, and connect
   the agreed iOS graduate capabilities. Its current `app.ustc.edu.cn` course
   lookup differs from CLI `yjs1.ustc.edu.cn`; this is not a mechanical endpoint
   replacement. Retain lecture detail and semester identity requirements.
   The [YJS1 extraction](ustc-yjs1.md) preserves CLI request stages, term
   cache semantics and graduate projections.
   The [static/app extraction](ustc-static.md) retains the existing iOS scalar
   projection, dated lectures and canonical-or-legacy course matching.
5. **Remaining university protocol rules.** Share portable CAS/service request
   and response rules where both clients need them, with representative login
   responses and native integration evidence. Keep platform interaction,
   credential storage and session lifecycle at the edge. Native OTP, fingerprint
   and anti-bot support is covered by encrypted API fixtures and local
   proof-of-work verification. The [CAS/service extraction](ustc-cas.md) records
   the compatibility boundary and the newer native defenses.

Preserved client contract differences:

| Area | Current difference |
| --- | --- |
| JW exams | CLI maps the first three table columns to course name, lesson code and type; iOS maps lesson code, type and course name. CLI's later columns are location/seat/status; iOS keeps room/building/district/detail. Existing fixtures cannot establish the actual upstream table shape. |
| JW scores | CLI expects numeric credits/GPA and composes ranking text. iOS's legacy parser reads string-valued entries, preserves absent GPA, and needs separate major/rank/count fields. |
| Curriculum | CLI exposes course metadata and schedule text. iOS persists dated lecture occurrences from the static feed, plus user-selected extra courses. |
| Blackboard | CLI combines explicit calendar IDs, events and grade status pages; iOS imports selected events with localized course names and end dates. |
| Graduate | CLI uses YJS1 term codes and schedule/score/exam/homework endpoints. iOS currently uses the mobile app course-name lookup and static course matching. |

These differences use explicit parser profiles and consumer tests, rather than
schema fallbacks. Existing fixtures are synthetic contract examples, not evidence
of a successful live university login.

## Original verification and completion criteria

- Shared fixtures specify request URLs, redirect identifiers, response
  precedence, empty tables, duplicate identifiers, missing details and malformed
  responses. Go and the real compiled Swift binding consume the same fixtures.
- Go tests additionally verify that course, teacher and localized schedule
  fields survive decoding for the CLI adapter.
- Run uncached race-enabled tests and `go vet` in the root and mobile modules.
  Build device, simulator and host framework slices; run the Swift bridge suite
  on macOS and the iOS simulator.
- Run the CLI's full contract suite and the iOS native checks with the shared
  implementation on the actual production paths. Verify the iOS extra-course
  import and the CLI's no-lesson semester policy at their owning adapters.
- Consumers pinned the released Go module and matching framework distribution.
  Local replacements and unused binaries did not satisfy integration acceptance.
- The original distribution used two PRs. The first tested new symbols through
  the generated `LifeCore` binding while the root Swift package still built
  against its existing release. After framework publication, the second added
  the Swift wrapper, tests, archive URL and checksum together. This kept
  each commit buildable and retained the released-package CI check.
- Keep native/university-account acceptance explicit when interaction is still
  outstanding. Completion of the first slice does not complete the whole
  university extraction Task.
