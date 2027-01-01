# Undergraduate catalog and score metadata

Core #19 under Task #12 extracted the catalog and score metadata protocols into
`ustc`.

`CatalogSemestersURL` and `CatalogLessonsURL(semesterID, page, pageSize)` construct the
catalog requests. The school client starts at page 1 and requests 500 rows per
page. JW score metadata uses `ScoreSemestersURL` and `ScoreTypesURL`.

`ParseUndergraduateSemesters` handles the exact seven-field array consumed by
both catalog semester listing and JW score metadata. `ParseScoreSheetTypes`
retains the integer ID array. Both consume the first JSON value and preserve
source order, duplicates, zero values, strict field types and nil versus empty
arrays. Neither chooses a semester, display name or transcript type.

`ParseCatalogLessonPage` first tries a direct `[]Lesson`, then a
`{rows,totalPage}` object, using strict whole-document JSON decoding for both
attempts. It reuses the existing `Lesson` fields and localized-text decoding.
The `Direct` flag also covers JSON null, which succeeds as a nil direct array.
The school client returns a direct response immediately, replacing accumulated
pages. It appends rows from page envelopes until `totalPage` is zero or the
requested page reaches it. Page decoding and accumulation are separate.

Callers choose the semester and transcript type. Request execution owns HTTP
headers, status handling and catalog-to-JW fallback. The parser preserves JSON
error types so the caller can supply endpoint context.

`ustc/testdata/catalog_cases.json` contains synthetic fixtures for both lesson
shapes, nil and empty results, order, duplicates, JSON framing, field types and
URL construction.
