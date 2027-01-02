# 逐页读取课程和待办

课程列表用 `client.Catalog.Courses.Pages`，待办列表用 `client.Workspace.Todos.Pages`。两者都会在循环继续时请求下一页，提前退出循环就不会再发请求。

<a name="partial-and-complete-results"></a>

## 读到一半失败了，前面几页还能用吗？

假设待办共有三页，第三页请求超时。界面可以继续显示前两页，但要提醒用户还有内容没有加载。若要[统计待办总数](../example_test.go)、导出文件、替换缓存或确认只有一条匹配记录，就需要等到所有页都读取成功。

即使一条记录都没读到，也要先判断遍历有没有报错。只有完整读取后结果仍为空，才可以清空旧缓存。

<a name="progress-and-termination"></a>

## 从中断处继续

调用方自己控制页码时，可用 [`pagination.Progress`](../pagination/example_test.go) 记住下一页，和已经接收的记录一起保存。

- 接收一页后调用 `AfterPage` 更新进度。当前页为空但服务端提示还有下一页时，也要更新。
- 第三页失败就重试第三页。切换账号、数据源或筛选条件后，从第一页重新开始。
- 进度按传入的记录数累计。若要统计去重后的数量，请先去重再更新进度。

接入其他按页码查询的接口时，可向 [`pagination.Iterate`](../pagination/iterate.go) 传入一个函数，由它请求并校验一页数据，再通过 `HasMore` 指明是否继续。
