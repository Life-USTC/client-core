# USTC protocols

The `ustc` package provides request construction, response decoding and typed
projections for university systems. `school` adds authenticated data reads and
`passport` handles sign-in workflows. University CAS and Life@USTC OAuth are
separate protocols. The caller owns credential acquisition and persistence,
session lifetime, semester selection, presentation and synchronization policy.
[Core task #12](https://github.com/Life-USTC/client-core/issues/12) tracks the
original university protocol extraction.

## Undergraduate course table

The JW helpers construct the course-table and selected-semester `get-data`
URLs. They extract the numeric student identifier from `/course-table/<id>` or
`/course-table/info/<id>` in the final redirect URL.

`ParseCourseTable` takes nonempty `studentTableVm` fields first, followed by
top-level fields. If neither supplies lesson details, `lessonId2Lesson` provides
matching details in sorted identifier order. The returned identifiers are
sorted and unique. List-provided details retain their order, and details found
by map lookup can repeat if the source ID list contains duplicates. An empty
or missing identifier list produces an empty table.

Results retain lesson, course, teacher and localized schedule fields. Callers
can use these directly or combine them with a separate section or lecture feed.
[Core #13](https://github.com/Life-USTC/client-core/issues/13) tracks this slice.

## Other supported protocols

| Area | Contract |
| --- | --- |
| Undergraduate catalog and score metadata | [Direct and paginated lesson responses, semester metadata and score sheet types](ustc-catalog.md) |
| Undergraduate scores and exams | [Numeric and scalar scores, status and room table layouts](ustc-academic.md) |
| Blackboard | [Explicit calendars, grade associations and selected events](ustc-blackboard.md) |
| Graduate YJS1 | [Graduate terms, course schedules, scores, exams and homework](ustc-yjs1.md) |
| Graduate course matching | [App course-code lookup, public semester section index and legacy curriculum formats](ustc-static.md#match-on-the-device) |
| Authentication | [CAS forms, browser flows, service redirects and portal token authentication](ustc-cas.md) |

The protocol fixtures use synthetic data and document response shape and
request construction. A live sign-in check exercises separate session behavior.
