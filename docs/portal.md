# 中国科大移动门户

[`school/portal`](../school/portal) 提供校方服务的只读查询。
在 Go 中优先调用类型化方法。需要动态选择操作时，可以先离线查参数，再调用 `Client.Call`。

## 查找功能和参数

- `portal.Features()` 按栏目列出功能。`directory` 仅表示有入口，`summary` 只提供摘要。当前账号能看到的服务以 `Client.HomeServices` 为准。
- `portal.Operations()` 按名称列出查询。用 `portal.Lookup(name)` 查找操作，调用 `Schema()` 获取输入与输出约束。参见[可运行的课表参数示例](../school/portal/operations_test.go)。
- `Client.Call(ctx, name, input)` 接收 JSON 对象，`nil` 等价于 `{}`。用 `errors.Is` 区分未知操作 `ErrOperation`、参数错误 `ErrInput` 和会话错误 `ErrSession`。

课表的 `semesterId` 来自 `academic.semesters`。日期使用校园本地的 `YYYY-MM-DD`，分页从 1 开始。
教室查询只列出占用记录，未列出的教室未必开放。

## 会话和权限

公开服务可以使用 `portal.NewClient(nil, "")`。个人查询需要已有的门户授权，凭据由调用方取得、保存和更新。
[平台登录和校方登录](../example_test.go)各自独立。

- 已知教学身份时，将令牌和 `undergraduate` 或 `graduate` 传给 `NewAuthenticatedClient`。
- 需要识别身份时，向 `NewSessionClient` 传入 `passport/portal.Session`。遇到 `login.ErrIdentity` 时，从返回的 `IdentityInfo.Available` 选择身份后再创建客户端。

[认证客户端](../school/portal/session.go)首次访问各服务时分别建立会话，同一账号可复用客户端。
切换账号时创建新客户端。不要记录令牌、Cookie 或个人查询结果。更多细节见 [CAS 和服务会话](ustc-cas.md)。

## 真实接口验证

`go test ./school/portal` 默认离线验证功能目录和 Schema。[联网测试](../school/portal/live_test.go)需要显式开启。
在测试进程中提供 `USTC_PORTAL_TOKEN` 和 `USTC_IDENTITY`。第一条命令从每个站点的空会话开始，第二条单独读取个人教务数据。

```sh
USTC_PORTAL_LIVE=1 go test -count=1 -timeout 12m ./school/portal -run '^TestPortalLive$'
USTC_PORTAL_ACADEMIC_LIVE=1 go test -count=1 -timeout 9m ./school/portal -run '^TestPortalAcademicLive$'
```
