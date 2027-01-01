# 中国科大服务协议

登录后，用 `school.Client` 查询教务数据，用 `school/portal.Client` 访问校园服务。
调用方负责选择账号、管理凭据和保存数据。学校统一身份认证（CAS）和 Life@USTC 的 OAuth 授权相互独立。

[校方客户端](../school/client.go) · [门户会话](portal.md#会话和权限)

## 本科生课表

教务系统（JW）的课表可能同时包含嵌套和顶层的教学班数组。用 `ParseCourseTable` 解析已有响应。
登录后读取课表时，教学班 ID 数组明确为空会返回 `school.ErrNoLessonData`，响应结构无法识别则返回 `school.ErrSchemaChanged`。
按学期导入时，只有确认该学期无课才可跳过。

[课表解析器](../ustc/course_table.go) · [响应测试](../school/errors_test.go)

## 其他协议

| 服务 | 接入说明 |
| --- | --- |
| 身份认证 | [CAS 和服务会话](ustc-cas.md) |
| 本科生课程目录 | [教学班分页和元数据](ustc-catalog.md) |
| 本科生教务 | [成绩与考试](ustc-academic.md) |
| Blackboard | [日历与作业](ustc-blackboard.md) |
| 研究生教务 | [研究生系统 YJS1](ustc-yjs1.md) |
| 研究生选课 | [在本地匹配选课记录和公开索引](ustc-static.md#在本地匹配教学班) |
