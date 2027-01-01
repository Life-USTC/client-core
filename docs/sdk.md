# Go SDK 使用指南

运行 `go test ./...` 会编译[公开查询示例](../examples/semester/main.go)和[登录后查询示例](../example_test.go)。只有公开查询可以在没有凭据时直接运行。

## Life@USTC 平台

`life.NewClient` 使用传入的 HTTP 客户端访问公共目录，发出请求时不会附加工作台的 Bearer 令牌。
访问个人数据时，通过 [`Options`](../life.go) 提供令牌。复用同一个客户端后，并发请求可以共享可选的 `Refresh` 回调结果。
客户端会在内存中保留新令牌。如果需要重启后继续使用，请在回调中保存新令牌。

每次调用都应传入设有截止时间的 `context`。用 `ReadPolicy` 限制并发数，为可安全重试的读取请求设置重试策略。大批量读取见[增量分页](incremental-pagination.md)。

- HTTP 状态码表示失败时，用 `errors.As` 提取 `*life.ResponseError`。
- HTTP 请求成功但响应不可用时，用 `errors.Is` 判断是否为 `life.ErrInvalidResponse`。
- 其他接口可通过 `client.REST()` 调用[自动生成的客户端](../server/openapi)。

## 中国科大校园服务

查询公开数据时，`life.NewCampus` 可使用零值配置。查询教务数据时，传入[门户授权和教学身份](portal.md#会话和权限)或已配置的 `school.Client`。
调用 `Schedule` 时，请从 `campus.Academic.Semesters` 选择学期 ID。Life@USTC 公共目录的学期 ID 与校方 ID 不能混用。

用 `school.Client.Curricula` 导入全部课表时，只有 `school.IsNoLessonData(err)` 确认学期无课才可跳过。
用 `errors.As` 提取 `*school.Failure`，查看服务、操作和状态，再用 `errors.Is` 区分[访问、传输和解码错误](../school/errors.go)。
