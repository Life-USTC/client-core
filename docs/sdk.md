# 在 Go 项目里查询课程和待办

按[安装说明](../README.md#安装)添加依赖后，在 Go 文件里导入 `life "github.com/Life-USTC/core-sdk"`。先看要查的数据在哪里。

| 要做的事 | 创建客户端 | 需要的凭据 |
| --- | --- | --- |
| 查当前学期或搜索公开课程 | `life.NewClient` | 无 |
| 查自己的待办或已收藏教学班的课表 | `life.NewClient` | Life@USTC 访问令牌 |
| 直接查教务系统的课表或成绩 | `life.NewCampus` | 校方门户令牌和本科生或研究生身份，或已登录的 `school.Client` |

## 查询当前学期

[完整示例](../examples/semester/main.go)先把 Life@USTC 站点地址传给 `life.NewClient`，再调用 `client.Catalog.CurrentSemester(ctx)`。返回值的 `NameCn` 就是学期名称。创建客户端不会发起请求，查询公共目录时也不会发送个人令牌。

## 读取自己的待办

在 [`life.Options`](../life.go) 里填入 `Token`，再调用 `client.Workspace.Todos.Pages`。[统计待办数量的示例](../example_test.go)从环境变量 `LIFE_USTC_TOKEN` 读取令牌，逐页累加记录数。任何一页读取失败都要停止计数，避免把部分结果当作总数。详见[分页与重试](incremental-pagination.md)。

同一账号可以复用客户端。若同时提供了 `Token` 和 `Refresh`，多个并发请求可以共用一次刷新的结果。SDK 将新令牌保存在内存里。若要在程序重启后继续使用，请在 `Refresh` 回调中保存它。

## 查询教务系统的课表

1. 用 `life.NewCampus` 创建客户端。在 `life.CampusOptions` 中填写 `PortalToken` 和 `Identity`，或只传入配置好的 `School`。两种方式只能选一种。
2. 调用 `campus.Academic.Semesters(ctx)`，从结果中找到目标学期的 `ID`。校方与 Life@USTC 各自为学期编号，不能直接套用公共目录的 ID。
3. 调用 `campus.Academic.Schedule(ctx, semesterID)` 读取课表。要查成绩，调用 `campus.Academic.Scores(ctx)`。

[教务示例](../example_test.go)演示了如何用本科生身份列出学期。一个人有多个身份时，先[确认要用的教学身份](portal.md#会话和权限)。

## 请求失败时

为每次请求设置超时。平台请求可用 `ReadPolicy` 限制并发数，并对可安全重试的读取操作设置重试策略。常用方法未覆盖的接口可以通过 `client.REST()` 调用[生成的客户端](../server/openapi)。

| 现象 | 如何判断 |
| --- | --- |
| 平台返回 HTTP 错误状态码 | 用 `errors.As` 提取 `*life.ResponseError` |
| 平台返回成功状态码，但内容无法使用 | 用 `errors.Is` 检查 `life.ErrInvalidResponse` |
| 校方查询失败 | 用 `errors.As` 提取 `*school.Failure`，查看服务、操作和状态。用 `errors.Is` 区分[具体原因](../school/errors.go) |
| 批量导入课表时某学期没有数据 | 调用 `school.Client.Curricula` 后，只有 `school.IsNoLessonData(err)` 为真才可以跳过该学期 |
