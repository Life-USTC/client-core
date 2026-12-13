# Graduate course lookup and legacy Static curriculum

## Match on the device

The graduate app and the CLI's YJS1 integration use separate protocols. For
the app flow, keep the private response in the native session.

1. Call `school.NativeClient.FetchGraduateAppCourses` with the app-owned HTTP
   client. Parse the result locally with `ustc.ParseGraduateAppCourseCodes`.
   Stop on a failed read or parse. Keep the payload and codes out of logs,
   analytics and requests to Life Server.
2. Use a separate public client for `getSemesterSectionIndex`. Its only input
   is the upstream semester ID, as in
   `GET /api/catalog/semesters/461/section-index`. An empty `sections` array
   means the semester exists. HTTP 404 means it is unknown.
3. Match each section's `code` against the selected lesson codes. Keep the
   section's `jwId` as its identity, even when codes repeat. The nested
   `course.code` identifies the course. When adapting to the legacy matcher,
   populate both `lessonCode` and `lesson_code` with the same nonempty section
   code. A missing alias can otherwise match an empty capture.

## Legacy projection

Core #19 under Task #12 extracted the original iOS Static projection and
graduate course-name matching into `ustc`. The current public Static feed no
longer publishes the curriculum files. `FetchGraduateCourseIDs` remains
available for clients that supply a compatible Static source.

The original callers were `USTCCurriculumHelper.updateCourse`,
`updateGraduateCurriculum`, `USTCSchool.updateCurriculumFromUSTC`, and both
additional-course view loaders. Those helpers and views used SwiftyJSON values.

`ParseStaticSemesters`, `ParseStaticCourseList` and `ParseStaticCourse` preserve
array order, duplicate IDs, per-entry defaults and raw epoch seconds. Native
adapters still construct Dates, select the current semester, upsert SwiftData
objects, replace lectures and merge user-selected extra course IDs.

The scalar accessors follow pinned SwiftyJSON 5.0.2 (`af76cf3`):

- `stringValue` keeps strings and scalar number/bool text; missing/null/compound
  fields become empty strings. Optional `.string` preserves absent versus empty.
- Nonoptional `doubleValue` and `intValue` use `numberValue`. They accept ordinary
  numeric strings, including whitespace and the decimal prefix accepted by
  Foundation's NSDecimalNumber; invalid strings keep the zero default.
- Optional `.int` uses `number` and does not parse strings. Lecture index `"0"`
  stays absent, while numeric zero and false are present zero values.
- `arrayValue` accepts arrays only. Object roots produce an empty list, while
  an array course-detail root produces the same default course as the helper.
  Malformed JSON and non-object/non-array fragments remain errors.

The private defaulting-number helper is deliberately small: it handles the
existing field formats without a dependency or general NSDecimalNumber emulator
for pathological decimal ranges. Optional score helpers moved to `scalar_json.go`
unchanged and retain their prior behavior. The static fixtures distinguish the
optional and defaulting paths, including numeric strings, booleans and nil/zero.

The original producer emitted `description`. The importing helper read
`detailText`, so the parser preserves its absence. Epoch seconds retain
their original scale.

## Graduate matching

`ParseGraduateAppCourseCodes` reads only the `d.lists` array and `course_name`.
It keeps the first ASCII parenthesis capture from each name, including empty
captures, whitespace and repeated codes. Full-width parentheses are not
normalized, and a parenthesis pair spanning a newline is skipped, matching the
existing Swift regex. `MatchStaticCourses` tests canonical `lessonCode` OR raw
`lesson_code`, preserving static-list order and repeated IDs. An empty captured
code can match a missing/default field. No captured code produces no match.
The additional-course view continues to display the canonical field only.

## Verification

`ustc/testdata/static_cases.json` contains synthetic contracts from the real
helpers/views and pinned scalar accessors. A bounded macOS Foundation/Swift probe
confirmed normal numeric-string conversions, invalid-string defaults and regex
newline behavior. All 38 fixture cases were also compared with the pinned
SwiftyJSON source and original Swift regex on macOS. Go tests cover every
projection and app-code case. Mobile and raw compiled Swift binding tests consume
the same semester, list, detail, matching and request-path fixtures.

Core tests use synthetic school responses for rejected, interrupted, canceled
and malformed reads. The iOS repository owns the mobile adapter and checks
its compiled Swift bindings, persistence and re-import behavior. University
sign-in and production OAuth require separate acceptance.
