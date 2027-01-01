# Undergraduate scores and exams

Choose the parser for the source payload. JW provides score and exam formats
with different rules for types, missing values and ordering.
[Score and exam fixtures](../ustc/testdata/academic_cases.json)

## Scores

`ParseNumericScores` takes typed numeric fields and a semester-name lookup.
Absent grade points default to zero. `ParseScalarScores` keeps the source
order and leaves absent or unparseable grade points unset. Keep that
distinction when combining the two formats. Credits can default to zero.
[Score parsers](../ustc/scores.go)

## Exams

`ParseExamStatusTable` handles the JW table with optional location, seat and
status. `ParseExamRoomTable` handles the eight-column table with separate
room, building and district fields. Keep raw date text until the caller
knows how to interpret it, including unknown dates. Catalog JSON exams
use a separate decoder.
[Exam parsers](../ustc/exams.go)
