# USTC protocols

Use `school.Client` for authenticated academic reads and `school/portal.Client`
for campus services. The caller chooses the account and owns credentials and
persistence. USTC CAS and Life@USTC OAuth authorize separate services.
[School client](../school/client.go) · [Portal sessions](portal.md#会话和权限)

## Undergraduate course table

JW course tables can contain both nested and top-level lesson arrays. Use
`ParseCourseTable` for a captured payload. The authenticated reader reports
an explicit empty lesson-ID array as `school.ErrNoLessonData` and an
unrecognized response as `school.ErrSchemaChanged`. During a semester import,
skip only the confirmed empty result.
[Parser](../ustc/course_table.go) · [Response tests](../school/errors_test.go)

## Other supported protocols

| Area | Integration notes |
| --- | --- |
| Authentication | [CAS and service sessions](ustc-cas.md) |
| Undergraduate catalog | [Lesson pages and metadata](ustc-catalog.md) |
| Undergraduate records | [Scores and exams](ustc-academic.md) |
| Blackboard | [Calendar and homework](ustc-blackboard.md) |
| Graduate records | [YJS1](ustc-yjs1.md) |
| Graduate course matching | [Private enrollments and the public index](ustc-static.md#match-on-the-device) |
