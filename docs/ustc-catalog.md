# 本科教学目录与成绩元数据

开课接口返回数组，或返回含 `rows` 和 `totalPage` 的分页对象。`ParseCatalogLessonPage` 保留这两种格式的区别。
读取过程中，直接返回的数组或 `null` 会取代此前累积的分页结果。显式空数组和 `nil` 可能含义不同。
读取会保留重复行，遇到中间的空页会继续翻页。超过 `pagination.DefaultMaxPages` 时返回
`pagination.ErrPageLimit`，并丢弃未读完的目录结果。[读取课表](../school/curricula.go)时仍可使用 JW 已提供的课程明细。
[开课解析器](../ustc/catalog.go) · [读取测试](../school/catalog_test.go)

教学目录和 JW 成绩元数据共用本科学期解析器。调用方选择学期和成绩单类型，解码时保留服务端顺序。
[目录测试样例](../ustc/testdata/catalog_cases.json)
