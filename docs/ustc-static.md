# 研究生选课查询和旧版静态课表

<a name="match-on-the-device"></a>

## 在本地匹配教学班

1. 在当前用户的校方会话中调用 `FetchGraduateAppCourses`，用 `ParseGraduateAppCourseCodes` 解析响应。个人选课记录和教学班代码只保存在本地。
2. 用独立的公开客户端调用 `getSemesterSectionIndex`，只传入校方学期 ID，获取该学期的公开教学班索引。`sections` 是空数组时，学期仍然存在。HTTP 404 表示学期未知。
3. 用选课记录里的非空代码匹配教学班的 `code`，以 `jwId` 标识教学班。嵌套的 `course.code` 标识课程。适配旧版匹配器时，要同时填写 `lessonCode` 和 `lesson_code`，否则提取出的空字符串可能误匹配缺少代码的记录。

[校方客户端](../school/native.go) · [OpenAPI 接口](../server/openapi/openapi.json) · [匹配与转换](../ustc/static.go)

## 读取旧版课表

旧版公开数据源已停止发布课表文件。读取归档数据时，请指定兼容数据源的基础 URL。
旧版解码器保留数组顺序、重复 ID 和原始秒级时间戳。带默认值的数值字段也接受数字字符串，可选数值字段会区分缺失和显式的零。

[旧版格式样例](../ustc/testdata/static_cases.json)

## 旧版匹配规则

研究生应用的解析器会提取每个课程名称中第一对半角圆括号的内容，保留空值和重复项。
旧版匹配器保留原有顺序和重复 ID。新接入请使用上面的公开索引匹配流程。

[匹配样例](../ustc/testdata/static_cases.json)
