# 增量分页

使用 `Catalog.Courses.Pages` 或 `Workspace.Todos.Pages` 逐页读取课程或待办。
接入其他按页码查询的接口时，向 [`pagination.Iterate`](../pagination/iterate.go) 传入取页函数，由它校验每一页并告知是否还有数据。退出循环后就会停止请求。

<a name="partial-and-complete-results"></a>

## 何时可以使用结果

交互界面可以一边展示已接收的数据，一边加载下一页。若后续请求失败，请标明结果不完整。
导出、替换缓存或判断是否唯一匹配时，要等所有页面都读取成功。只有完整遍历后结果仍为空，才可清空原快照。

<a name="progress-and-termination"></a>

## 续页与重试

需要恢复进度时，将 [`pagination.Progress`](../pagination/example_test.go) 和已接收的数据一起保存。
每接收一页就更新进度，包括空页。请求失败时重试同一页。切换账号、后端或查询条件后从头开始。
进度会统计重复记录，如需去重，请在更新进度前过滤。
