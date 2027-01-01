# CAS 登录与服务协议

中国科大 CAS 用于建立校方服务会话。调用方选择凭据，保护认证状态，并在需要时重新授权。
[校方登录](../school/browser.go) · [浏览器登录流程](../passport)

## HTTP 表单登录

将最终响应的 URL 传给 `ParseCASLoginPage`。跳转到预期服务可能意味着已有会话，可实际读取服务数据确认权限。
遇到 OTP 验证时，使用能够完成验证的认证器。日志中勿记录凭据和认证 URL。
[HTTP 流程](../ustc/cas.go) · [模拟表单样例](../ustc/testdata/cas_cases.json)

## 浏览器与旧版服务登录

Blackboard 原生链接解析器从第一个链接提取候选跳转地址。解析出完整地址后，先核对目标再跳转。
CAS 页面检测用于判断当前跳转状态。
[旧版辅助函数](../ustc/cas_native.go) · [跳转测试样例](../ustc/testdata/cas_native_cases.json)

## 使用门户令牌进行 HTTP 认证

传入已签发的门户令牌，并明确指定 `undergraduate` 或 `graduate` 身份。每次独立授权都使用新的 Cookie 容器（Cookie Jar）。
任一门户字段被设置时，`school.Client` 就会使用门户授权，并返回该流程的错误。
确认选定的 `Program` 与目标教务接口相符。
[门户认证器](../passport/portal/http.go) · [校方客户端](../school/browser.go)

所选身份须能被唯一确定。用一次已认证的服务查询验证身份，以确认目标服务实际识别的账号。
[身份与会话测试](../passport/portal/http_test.go)

通过私有管道与 `ustc-passport portal` 交换逐行 JSON，每条 `request` 只执行一次 HTTP 请求。
授权期间由 SDK 处理重定向并管理 Cookie。按提供的 `Cookie` 请求头发送，未提供时也省略该请求头。
宿主可保存响应中的 Cookie 供后续服务请求使用。宿主负责执行超时限制，取消请求时应终止辅助进程。
日志中勿记录请求 URL 或任一管道的内容。
[通信协议](../cmd/ustc-passport/portal.go) · [协议测试](../cmd/ustc-passport/portal_test.go)
