# Life@USTC Core SDK

用 Go 查询中国科大的课表和考试安排，读取 Life@USTC 待办。

## 安装

需要 Go 1.26 或更高版本。在项目根目录运行以下命令。如果从空目录开始，先执行 `go mod init example.com/semester`。

```sh
go get github.com/Life-USTC/core-sdk@7632aa58e3f8
```

## 查询当前学期

在同一目录运行[示例程序](examples/semester/main.go)。它会调用 `client.Catalog.CurrentSemester` 并打印学期名称，无需登录。

```sh
go run github.com/Life-USTC/core-sdk/examples/semester
```
