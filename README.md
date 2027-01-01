# Life@USTC Core SDK

在 Go 中访问 [Life@USTC](https://life-ustc.tiankaima.dev) 和中国科大校园服务。
用 `life.NewClient` 查公共目录和个人工作台，用 `life.NewCampus` 查校方教务数据。

使用 Go 1.26 及以上版本安装主分支。[早期版本](https://github.com/Life-USTC/core-sdk/releases)沿用原模块路径。

```sh
go get github.com/Life-USTC/core-sdk@main
```

在仓库根目录运行 `go run ./examples/semester` 即可[查询当前学期](examples/semester/main.go)，无需登录。

[使用指南](docs/sdk.md) · [移动门户](docs/portal.md) · [命令行工具](https://github.com/Life-USTC/cli) · [MIT 许可证](LICENSE)

<a name="review-an-openapi-sync"></a>

审阅 OpenAPI 同步时，请[核对服务端契约版本和 CI 结果](docs/architecture.md#验证)。
