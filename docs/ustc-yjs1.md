# Graduate YJS1 protocol extraction

YJS1 supplies graduate terms, schedules, exams, scores and homework.
Graduate app enrollments use a separate format.
[Graduate enrollment matching](ustc-static.md#match-on-the-device)

## API and caller responsibilities

Use the graduate `school.Client` for authenticated reads. The lower-level
`ustc` parsers and form builders let callers own transport and session
handling. Score info, profile and rows can be validated separately.
The current row queries read one bounded page. Term selection uses the
requested term when provided, then the current term, then the first.
[School client](../school/graduate.go) · [Forms and parsers](../ustc/yjs1.go)

## Preserved behavior

- A non-success response code or multiple `datas` entries produces an
  error. Missing or null term rows remain nil. An explicit empty list
  stays distinct.
- Keep time and week text together when the upstream schedule cannot pair
  them. Exam dates are display strings and may need caller interpretation.
- Homework takes an explicit clock and timezone. A zero grade counts as
  graded, and a submission takes precedence over deadline status.
  Start and deadline comparisons are strict.
  [Projection rules](../ustc/yjs1_projection.go)

## Fixtures

Synthetic cases cover response shapes, term and field precedence,
ordering, errors and time boundaries.
[YJS1 fixtures](../ustc/testdata/yjs1_cases.json)
