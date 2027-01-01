# Graduate YJS1 protocol extraction

The `ustc` package implements the graduate YJS1 protocol. The graduate course
lookup on `app.ustc.edu.cn` and the legacy static curriculum feed use separate
formats. [Core #19](https://github.com/Life-USTC/client-core/issues/19) tracks
the shared protocol extraction.

## API and caller responsibilities

| Service | Shared API |
| --- | --- |
| Terms | Schedule endpoint constants, `YJS1ScheduleTermsForm`, `ParseYJS1Terms` |
| Curriculum | `YJS1ScheduleRowsForm`, `ParseYJS1Curriculum` |
| Exams | Exam endpoint constants, `YJS1ExamRowsForm`, `ParseYJS1Exams` |
| Scores | Score endpoint constants, `ParseYJS1ScoreInfo`, `ParseYJS1ScoreProfile`, `YJS1ScoreRowsForm`, `ParseYJS1Scores` |
| Homework | Homework endpoint constants, `YJS1HomeworkTermsForm`, `YJS1HomeworkRowsForm`, `ParseYJS1UserID`, `ParseYJS1Homework` |

The caller owns authentication, credentials, HTTP methods/headers, response-status
checks, response-body reading, session reuse and request order. Score info and
profile parsing are separate so each response is validated before the next
request. The final score parser accepts those parsed values and the score rows.
The exam-term, score-info and score-profile requests use an empty form. Row
requests use page 1 and size 999. The returned page bounds the result.

`ParseYJS1Terms` returns every term in source order with its original code, dates,
name fallback and current flag. The school client uses an explicitly requested
term if supplied, then the current term, then the first term. Course
projections receive the selected semester ID. Absent or null term rows remain
nil. An explicit empty row list remains a nonnil slice.

## Preserved behavior

- JSON decoding accepts the first JSON value, keeps strict string fields and
  decodes mixed score values with the existing default `encoding/json` number
  behavior. An empty or `"0"` response code succeeds; other codes retain the
  current error text. A single `datas` entry supplies rows regardless of its key.
  Multiple entries are rejected as ambiguous, including empty/null siblings;
  choosing an arbitrary map entry could silently import the wrong academic data.
  Absent/null/empty `datas` remains an empty result. No endpoint-specific key is
  inferred without an authoritative upstream contract.
- Course IDs use the leading numeric part of `WID`; names and codes retain
  existing whitespace handling. Teachers retain delimiter splitting, sorting
  and deduplication. Schedule text pairs semicolon-separated times and weeks
  when counts match, otherwise preserves the existing combined display.
- Scores preserve numeric conversion, zero defaults, semester-name fallback,
  grade-detail deduplication and semester/course/lesson ordering. Summary fields
  prefer the detailed profile, then the first info row. Empty fields stay
  omitted; nonnumeric average-GPA text remains text.
- Exams preserve display-field precedence, raw start/end composition, optional
  seat/location/status fields and date/course/lesson ordering.
- Homework preserves submitted-ID precedence, raw date strings, deadline/course/
  title ordering and status precedence: graded, submitted, overdue, not started,
  pending. Numeric zero counts as a grade. The caller passes `time.Now()` and
  `time.Local` explicitly; the package does not read a clock or choose a timezone.
  Dates retain the three existing local-time layouts and strict before/after
  comparisons at the start/deadline boundaries.
- User-ID extraction retains the exact embedded `"USERID":"..."` pattern and
  original missing-ID error with the caller's app URL. CAS login is unchanged.

## Fixtures

`ustc/testdata/yjs1_cases.json` includes 56 parser cases, seven form cases, six
user-ID cases and 13 endpoint values. The synthetic examples cover response
shape, precedence, sorting, empty results, errors, exact query JSON, first-value
framing and explicit timezone boundaries.
