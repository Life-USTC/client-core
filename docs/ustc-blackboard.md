# Blackboard homework parsing

Blackboard has explicit calendar queries and a selected-events request. Choose
the corresponding decoder. [Core #16](https://github.com/Life-USTC/client-core/issues/16)
tracks the shared parser extraction.

| Source | Preserved result |
| --- | --- |
| Explicit calendars and calendar events | Event ID, calendar ID, item source ID, title, start, end, event type and calendar name |
| Portal course links and grade pages | Calendar-to-internal-course association and item-to-status association |
| Selected calendar events | Title, `calendarNameLocalizable.rawValue` and raw `endDate` |

`ParseBlackboardCalendarIDs` returns sorted unique course calendars, excluding
empty, `PERSONAL` and `INSTITUTION` IDs. `BlackboardCalendarEventsURL` uses
the full window from 0 through 4102444800000 milliseconds. Separate pure helpers
handle batching and split calendar identifiers. Event parsing preserves input
order, duplicate IDs and unmodified time strings. Missing or null string fields
are accepted. Non-string values in those fields cause a decode error.

`ParseBlackboardCourseIDs` reads course-launcher links and the label preceding
the first colon. `ParseBlackboardGradeStatuses` prefers the first activity type
and then the first grade-status cell, collapses whitespace and maps row IDs to
`_<id>_1`. Duplicate associations keep the last value. The grade parser
returns nil on a reader failure.

`ParseBlackboardSelectedCalendarEvents` uses the scalar text conversion for
numbers and booleans and preserves supplied strings. Missing or compound
fields produce empty strings. A top-level object yields an empty list.
Fragments, malformed JSON and trailing JSON are errors. Array order, duplicate
entries and unparsed date strings are preserved. It reads the selected-events
field names directly.

`school.Client.FetchHomework` applies a matching nonempty grade status to an
event, deduplicates by event ID and sorts the final homework items. Callers own
presentation, storage and the decision to synchronize those items. The
selected-events fields contain titles, course names and dates. They carry no
grade-status association.

`ustc/testdata/blackboard_cases.json` documents URLs, batching, selectors,
duplicate handling, scalar conversion, missing values and invalid input with
synthetic responses.

For an access check, use `school.Client.CheckBlackboard(ctx)` or
`school/portal.Client.CheckBlackboard(ctx)`. Blackboard authenticates its
proxy and application in separate steps. A proxy callback and an intermediate
application sign-in page may appear during the first step. After application
sign-in the check requires a readable calendar index, which may be empty.
It does not download events or grades.
