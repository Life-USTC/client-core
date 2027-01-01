# 查询中国科大移动门户

[`school/portal`](../school/portal) 提供只读查询。只想用 Go 查课表或成绩时，可以直接调用 [`campus.Academic`](sdk.md#查询教务系统的课表)。如果需要根据用户选择列出功能、显示参数或执行查询，再使用下面的门户接口。

## 会话和权限

公开查询用 `portal.NewClient(nil, "")`。查询个人数据需要先取得校方门户令牌。Life@USTC 的访问令牌不能代替它。

- **知道教学身份**时，调用 `portal.NewAuthenticatedClient(nil, token, identity)`。本科生传 `undergraduate`，研究生传 `graduate`。
- **需要识别身份**时，向 `portal.NewSessionClient` 传入 `passport/portal.Session`。如果收到 `login.ErrIdentity`，从返回的 `IdentityInfo.Available` 中选定身份，再调用 `NewAuthenticatedClient`。

[客户端](../school/portal/session.go)会在第一次访问每个校方服务时建立对应会话。同一账号可以复用客户端，切换账号时要重新创建。令牌由调用方保存和更新。日志中不要写入令牌、Cookie 或个人查询结果。

## 查一张课表需要哪些参数？

先运行下面的[离线示例](../school/portal/operations_test.go)，无需登录。

```sh
go test -v ./school/portal -run '^ExampleLookup$'
```

示例用 `portal.Lookup("academic.curriculum")` 找到课表查询，再调用 `Schema()` 读出必填字段 `semesterId`。实际查询分两步。

1. 调用 `academic.semesters`，从返回的学期列表中选择一个 ID。
2. 把这个 ID 填入 JSON 对象的 `semesterId` 字段，作为 `Client.Call(ctx, "academic.curriculum", input)` 的第三个参数。没有参数的查询可以传 `nil`，等同于 `{}`。

其他查询也可以通过 `portal.Operations()` 找到名称。日期按北京时间填写为 `YYYY-MM-DD`，页码从 1 开始。教室查询只返回占用记录，没列出的教室不一定开放。

## 为什么看得到入口，却查不到数据？

`portal.Features()` 列出各个栏目。标有 `directory` 的功能只提供入口，标有 `summary` 的功能只提供摘要。要知道当前账号能看到哪些服务，请调用 `Client.HomeServices`。

`Client.Call` 失败时，用 `errors.Is` 检查返回值。`ErrOperation` 表示操作名不存在，`ErrInput` 表示参数有误，`ErrSession` 表示需要检查[登录会话](ustc.md#登录后仍然读不到数据)。

## 验证真实接口

`go test ./school/portal` 默认只运行离线测试。要运行[联网测试](../school/portal/live_test.go)，请先为测试进程提供 `USTC_PORTAL_TOKEN` 和 `USTC_IDENTITY`。第一条命令为每个站点重新建立会话，第二条读取个人教务数据。

```sh
USTC_PORTAL_LIVE=1 go test -count=1 -timeout 12m ./school/portal -run '^TestPortalLive$'
USTC_PORTAL_ACADEMIC_LIVE=1 go test -count=1 -timeout 9m ./school/portal -run '^TestPortalAcademicLive$'
```
