# Graduate course lookup and legacy static curriculum

## Match on the device

Use `FetchGraduateAppCourses` within the caller's school session, then
parse the response with `ParseGraduateAppCourseCodes`. Keep the private
enrollment response and lesson codes local. Request the public semester
section index (`getSemesterSectionIndex`) through a separate public client
using only the upstream semester ID. An empty `sections` array indicates
an existing semester. HTTP 404 indicates an unknown semester.
[School client](../school/native.go) · [OpenAPI operations](../server/openapi/openapi.json)

Match nonempty enrollment codes to the section's `code`, using `jwId`
as section identity. The nested `course.code` identifies a course.
Populate both `lessonCode` and `lesson_code` when adapting to the legacy
matcher. An empty capture can otherwise match a missing code.
[Matching and projection](../ustc/static.go)

## Legacy projection

The legacy public feed discontinued curriculum files. Use a compatible
source and supply its base URL when reading archived data. The legacy
decoders preserve array order, repeated IDs and raw epoch seconds. Numeric
strings can populate defaulted numeric fields. Optional numeric fields
preserve absence separately from explicit zero.
[Legacy format fixtures](../ustc/testdata/static_cases.json)

## Graduate matching

The app parser retains the first ASCII parenthesis capture within a course
name, including empty or repeated captures. The legacy matcher preserves
source order and repeated IDs. Use the public-index matching guidance above
for new callers.
[Matching fixtures](../ustc/testdata/static_cases.json)
