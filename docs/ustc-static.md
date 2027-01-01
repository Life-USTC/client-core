# Graduate course lookup and legacy static curriculum

## Match on the device

The graduate app and YJS1 expose separate protocols. Keep the private
enrollment response within the caller's school session.

1. Call `school.NativeClient.FetchGraduateAppCourses` with the caller's HTTP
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

Core #19 under Task #12 extracted legacy curriculum projection and graduate
course-name matching into `ustc`. The public feed discontinued the legacy
curriculum files. Use a compatible source by supplying a `baseURL` to
`FetchGraduateCourseIDs` and other static curriculum reads.

`ParseStaticSemesters`, `ParseStaticCourseList` and `ParseStaticCourse` preserve
array order, duplicate IDs, per-entry defaults and raw epoch seconds. Callers
select the semester, interpret dates and decide how to persist or merge results.

The legacy scalar accessors have these conversion rules.

- `stringValue` keeps strings and scalar number or boolean text. Missing,
  null and compound fields become empty strings. Optional `.string` preserves absent versus empty.
- Nonoptional `doubleValue` and `intValue` use `numberValue`. They accept ordinary
  numeric strings, including whitespace and a decimal prefix. Invalid strings
  keep the zero default.
- Optional `.int` uses `number` and does not parse strings. Lecture index `"0"`
  stays absent, while numeric zero and false are present zero values.
- `arrayValue` accepts arrays only. Object roots produce an empty list, while
  an array course-detail root produces a default course.
  Malformed JSON and non-object/non-array fragments remain errors.

Optional score fields and defaulting fields keep distinct conversion behavior.
The fixtures distinguish numeric strings, booleans, nil and zero.
Legacy files may contain `description` without `detailText`. The parser reads
`detailText` as supplied. Epoch seconds retain their original scale.

## Graduate matching

`ParseGraduateAppCourseCodes` reads only the `d.lists` array and `course_name`.
It keeps the first ASCII parenthesis capture from each name, including empty
captures, whitespace and repeated codes. Full-width parentheses are not
normalized. A parenthesis pair spanning a newline is skipped.
`MatchStaticCourses` compares both `lessonCode` and `lesson_code`, preserving static-list order and repeated IDs. An empty captured
code can match a missing/default field. With no captured code, the result contains no matches.

`ustc/testdata/static_cases.json` contains synthetic semester, list, detail,
matching and request-path cases. It records 38 compatibility cases, including
validation of the numeric-string defaults and regex newline behavior.
