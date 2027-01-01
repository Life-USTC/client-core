# Undergraduate catalog and score metadata

The lesson endpoint returns either an array or a page object with
`rows` and `totalPage`. `ParseCatalogLessonPage` preserves that
distinction. A direct array or `null` replaces any accumulated
pages in the school reader. An explicit empty array and a nil result
can carry different information for callers. The reader preserves duplicate
rows and follows empty intermediate pages. Exceeding
`pagination.DefaultMaxPages` returns `pagination.ErrPageLimit` without partial
catalog results. [Schedule reads](../school/curricula.go) can still use
lesson details already supplied by JW.
[Lesson parser](../ustc/catalog.go) · [Reader tests](../school/catalog_test.go)

Catalog and JW score metadata share the undergraduate semester parser.
Callers select the semester and grade-sheet type. The metadata decoders
preserve server order.
[Catalog fixtures](../ustc/testdata/catalog_cases.json)
