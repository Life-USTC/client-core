# Core SDK 架构

| 组件 | 职责 |
| --- | --- |
| Life@USTC 服务端 | 管理数据和权限，保存变更，定义 API 契约 |
| Core SDK | 提供类型化的 Go 客户端，处理校方协议、响应校验和通用计算 |
| 调用方 | 管理凭据和账号切换，保存本地数据，决定何时同步以及如何展示结果 |

常用查询见 [`life`](sdk.md)，自动生成的服务端客户端位于 [`server/openapi`](../server/openapi)。
校方服务由 [`school`](../school) 整合，其中 [`passport`](../passport) 负责登录，[`ustc`](../ustc) 负责解析协议。

## 日历计算

[`calendar`](../calendar) 使用调用方指定的时钟和每周起始日，将包含首尾两天的日期范围拆分成多次请求，并内置 `Asia/Shanghai` 时区数据。

## 响应解析

各数据源的解析器负责保留空值、记录顺序和特有字段。响应缺少集合可能意味着请求失败，只有明确返回空结果时才能清空已保存的记录。
详见[增量分页](incremental-pagination.md)和[校方协议](ustc.md)。

<a name="verification"></a>

## 核对 OpenAPI 同步结果

先确认本地服务端仓库的 `origin/main` 包含[锁定的提交](../server/openapi/provenance.json)。在 SDK 模块根目录运行以下命令，并将 `/path/to/server` 换成服务端仓库路径。

```sh
go test -race -count=1 ./...
go vet ./...
bash server/openapi/sync.sh verify /path/to/server
go generate ./server/openapi
git diff --exit-code -- server/openapi
```

审阅定时同步 OpenAPI 的 PR 时，检查 CI 是否针对当前最新提交运行。

```sh
branch=automation/openapi-contract
sha=$(gh pr view "$branch" --json headRefOid --jq .headRefOid)
gh run list --workflow ci.yml --commit "$sha" --json event,status,conclusion,url
```

若 CI 等待批准，先审阅变更再批准运行。若没有运行记录，用 `gh workflow run ci.yml --ref "$branch"` 手动触发。推送新提交后重新核对。
