# 中国科大移动门户

`school/portal` 将学校门户、教务系统和校园服务的只读查询封装成 Go 方法。

## 查找功能和参数

`portal.Features()` 返回根据移动门户 2.3.2 展示的栏目整理的离线目录。大厅部分包含
11 类、91 个入口。账号和学期变化会影响可见范围，可调用 `Client.HomeServices`
获取当前会话的实时目录。离线目录条目的 `Operations` 指出关联查询，`Coverage`
说明支持的范围。

| Coverage | 可获取的内容 |
| --- | --- |
| `query` | 已实现的具体查询。一个服务可以对应多个查询 |
| `academic` | 复用 `school.Client` 的教务查询 |
| `summary` | 门户首页或专题展示的数量、金额或通知摘要 |
| `menu` | 子系统的栏目和办事指南目录 |
| `directory` | 入口信息。子系统的数据查询待接入 |

`portal.Operations()` 枚举所有操作，`portal.Lookup(name)` 按名称查找。调用
`Operation.Schema()` 可从公开 Go 类型生成输入、输出 JSON Schema。查询结果使用库整理后的
字段和类型。操作枚举、目录和契约均可离线读取。

## 操作索引

| 查询目的 | 操作和参数 |
| --- | --- |
| 门户首页 | `home.sections`、`home.navigation`、`home.banners`、`home.shortcuts`、`home.weather`、`home.favorites`、`home.recommendations` |
| 大厅和专题 | `home.services` 可选 `keyword`，`home.search` 需要 `keyword`。从 `home.topics` 选择 `id` 传给 `home.topic-detail` 和 `home.topic-services` |
| 一件事和 AI 中心 | `home.recommended-guides`、`home.processes`。用 `ai.tags` 取得标签，`ai.directory` 支持 `tagId`、`keyword` 和分页 |
| 校园服务 | `bus.schedule`、`bus.gaoxin`、`bus.taihu`、`bus.gjy` 分别读取校园、高新、太湖路和国金院班车。另有 `office.meetings`、`library.services`、`library.hours` 和 `library.collections` |
| 教务和办事 | `teaching.directory`、`teaching.calendar`、`teaching.departments`、`graduate.guide`、`graduate.departure`。`teaching.rooms` 按 `date` 返回当天的占用记录。将 `teaching.semesters` 的学期 ID 作为 `semesterId` 传给 `teaching.lessons` 获取该学期全部开课 |
| 个人教务 | 将 `academic.semesters` 返回的学期 ID 作为 `semesterId` 传给 `academic.curriculum`。`academic.exams` 的学期可省略，另有 `academic.scores`、`academic.homework` |
| 第二课堂 | `young.active` 和 `young.ended` 分页返回报名中和报名已结束的活动，含活动时间、报名截止时间和学时 |
| 学习资源 | `learn.zones`、`learn.banners`、`learn.categories`、`learn.courses`、`learn.recommended`、`learn.popular` 和 `learn.zone-courses`。最后一项使用 `zoneNum`、`courseNum` 控制数量 |
| 资讯和学报 | `news.hot`、`news.notices`、`news.reports`、`news.congress-types`。将新闻或公告的 `id` 传给 `news.detail`。学报支持 `journal.recommended`、`journal.cited` 和 `journal.topics` |
| 查找教师和常见问题 | `faculty.search` 可按 `name` 和 `research` 筛选。将 `help.categories` 的分类 ID 转为正整数 `categoryId` 传给 `help.search`，可附 `keyword`，当前只返回首批结果 |
| 个人摘要 | `my.messages` 返回首页通知和未读数，`my.card` 返回金额摘要。`my.calendar` 需要 `date`。`my.calendar`、`my.applications`、`my.todos`、`my.library` 和 `my.reservations` 仅提供数量 |
| 版本信息 | `portal.versions` 获取更新日志，`portal.releases` 获取发布信息 |

日期按校园本地日期填写，格式为 `YYYY-MM-DD`。分页从 1 开始。
教室查询只返回已列出的占用信息，不能据此推断某一间教室一定开放。
班车、会议、教学日历及图书馆部分数据来自网页，页面结构变化可能导致解析失败。

## 会话和权限

已持有门户会话时，可将 `passport/portal.Session` 直接交给
`school/portal.NewSessionClient`。调用者负责取得、保存和更新门户授权。
构造会话时填写 `Session.PortalToken`，该字段默认从 JSON 输出中省略。

| 域名 | 认证和查询范围 |
| --- | --- |
| `i.ustc.edu.cn` | 门户网页 CAS 登录，读取大厅、专题、资讯、个人摘要等 |
| `app.ustc.edu.cn` | 通过服务大厅建立 CAS 会话，读取办事指南和常见问题 |
| `weixine.ustc.edu.cn` | 通过班车服务的统一认证入口登录，读取班车、校历、周会和图书馆菜单 |
| `young.ustc.edu.cn` | 用 CAS 回调换取第二课堂专用令牌，查询活动 |
| `catalog.ustc.edu.cn` | 由 `school.Client` 验证已登录会话，读取学期、院系、教室和开课。部分查询也可匿名访问 |
| `lib.ustc.edu.cn` | 公开的开放时间和馆藏分布 |
| `just.ustc.edu.cn` | 公开的学报推荐、引用和专题 |
| `learn.ustc.edu.cn` | 公开的学习资源栏目与课程 |
| `faculty.ustc.edu.cn` | 公开的教师主页检索 |

同一 Go 客户端按域名分别建立、复用会话。认证导航限制为目标服务和学校认证站点。
业务请求收到重定向或明确拒绝时返回 `ErrSession`，调用者可按需重新建立会话。
`academic.*` 复用个人教务接口，访问范围也包括表外的学校系统。
应用日志应省略门户令牌、服务 Cookie 和个人查询结果。
有关各站的认证协议，见 [USTC CAS](ustc-cas.md)。

## Go 库

可用已有的门户授权获取服务大厅目录。多个查询可共用同一个 `client`。

```go
package example

import (
    "context"

    login "github.com/Life-USTC/client-core/passport/portal"
    "github.com/Life-USTC/client-core/school/portal"
)

func Services(ctx context.Context, token string) ([]portal.HomeServiceGroup, error) {
    saved := login.Session{PortalToken: token}
    client, _, err := portal.NewSessionClient(ctx, nil, saved)
    if err != nil {
        return nil, err
    }
    return client.HomeServices(ctx, portal.HomeServiceDirectoryQuery{})
}
```

`NewSessionClient` 只使用 `Session.PortalToken`。第二个返回值 `login.IdentityInfo` 包含
`Current` 和 `Available`。若当前教学身份不明确，函数返回 `nil` 客户端、可选身份和
`login.ErrIdentity`，由调用者决定是否显式选择身份。只查询身份可用
`login.InspectIdentity(ctx, nil, saved.PortalToken)`，返回值不含学号或凭据。

已知令牌与身份时，也可直接创建客户端。

```go
package example

import (
    "context"
    "encoding/json"

    "github.com/Life-USTC/client-core/school/portal"
)

func Rooms(ctx context.Context, token, role, date string) (portal.ClassroomDay, error) {
    client, err := portal.NewAuthenticatedClient(nil, token, role)
    if err != nil {
        return portal.ClassroomDay{}, err
    }
    return client.Classrooms(ctx, portal.ClassroomQuery{Date: date})
}

func RecentActivities(ctx context.Context, client *portal.Client) (any, error) {
    return client.Call(ctx, "young.ended", json.RawMessage(`{"page":1,"pageSize":5}`))
}
```

`NewAuthenticatedClient` 根据明确指定的 `undergraduate` 或 `graduate` 教学身份建立独立会话。
传入的 HTTP 客户端用于配置传输层和超时。公开查询可直接使用 `portal.NewClient(nil, "")`。
要自行提供服务 Cookie，可用 `portal.NewClient(hc, token)` 共享 `hc` 的 Cookie Jar。
其可选的 `token` 只发送给 `i.ustc.edu.cn`。调用者可通过 `client.WithSchool(s)`
接入自行配置的 `*school.Client`，或通过 `client.WithYoungToken(token)` 提供仅用于第二课堂的令牌。
这两个方法返回配置后的客户端。认证请求默认超时 60 秒，门户业务请求默认超时 30 秒，
响应上限 32 MiB。

`client.Call(ctx, name, input)` 会先验证参数，再调用对应的类型化方法。
`nil` 输入等同于 `{}`，未知字段、缺少必填项或无效值会返回 `ErrInput`。
可以用 `errors.Is` 区分 `ErrOperation`、`ErrInput`、`ErrSession`、`ErrTransport`、
`ErrTooLarge` 与 `ErrResponse`。调用者取消或超时时保留上下文错误。

## 真实接口验证

`go test ./school/portal` 默认只运行离线用例。真实接口测试需要显式启用。
在测试进程环境中设置 `USTC_PORTAL_TOKEN` 和 `USTC_IDENTITY` 后，
以下命令会按表中顺序逐站请求，每个域名从独立空会话开始，公开查询不带凭据。
验证包含业务解析、输出 JSON Schema 和列表到详情的参数传递。
日志只显示查询名称、数量、结果形状和固定错误类别。范围为表内直接查询，不含 `academic.*`。

```sh
USTC_PORTAL_LIVE=1 go test -count=1 -v -timeout 12m ./school/portal -run '^TestPortalLive$'
```

验证个人教务时，使用同样的凭据环境变量，单独运行下列命令。测试先读取学期并选择课表的学期参数，
再验证课表、考试、成绩和作业的输出结构。日志不包含个人记录。

```sh
USTC_PORTAL_ACADEMIC_LIVE=1 go test -count=1 -v -timeout 9m ./school/portal -run '^TestPortalAcademicLive$'
```

可用 `USTC_PORTAL_ROOM_DATE` 指定有课日期，默认使用校园当天。只查单个域名时可将
`-run` 改为 `'^TestPortalLive$/^young[.]ustc[.]edu[.]cn$'`。单独运行详情子测试时可能缺少前置列表。
