# Undergraduate scores and exams

The undergraduate protocols use distinct score payloads and exam tables.
Select the parser that matches the response layout. The cases in
`ustc/testdata/academic_cases.json` document both layouts and score formats
using synthetic responses. [Core #15](https://github.com/Life-USTC/client-core/issues/15)
tracks the parser extraction.

## Scores

`ParseNumericScores` uses strict numeric JSON fields, numeric semester order
and zero for absent grade points. It preserves the response fallback precedence
and summary JSON. The caller supplies the semester-name lookup.
`NumericScoreListURL` requests an explicit semester list.

`ParseScalarScores` preserves response order. Strings keep their whitespace,
numbers and booleans convert to text, and absent or compound values become
empty text. Credits use zero when numeric conversion fails. An absent or
unparseable grade point stays nil, distinct from an explicit zero.

Metadata accessors accept numbers and booleans for GPA or rank fields and
require a string for a major name. Metadata presence and raw major, rank and
count fields are available for caller-specific presentation.
`ScalarScoreListURL` requests all semesters.

The scalar compatibility examples include conversion of `6.0`, `95`, `1e2`,
`0.0`, `1.25` and `1e-7` to `6`, `95`, `100`, `0`, `1.25` and `1e-07`.

## Exams

Both HTML profiles use `ExamArrangementURL`.

| Parser | Table layout |
| --- | --- |
| `ParseExamStatusTable` | Selects `table tbody tr` and reads descendant cell text. Four required columns name the course, lesson, type and date. Location, seat and status are optional. Sorts by date, course and lesson. |
| `ParseExamRoomTable` | Selects `#exams > tbody > tr` and reads direct cell text from UTF-8 input. Eight columns contain lesson, type, course, date, room, building, district and detail. Preserves row order. |

The shared `Exam` keeps room, location, seat and status distinct. Date strings
pass through unchanged, including unknown dates. Callers handle timezone
interpretation and date filtering. The catalog's exam JSON uses a separate
format from the JW HTML tables.
