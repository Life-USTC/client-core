# Blackboard 作业解析

`school.Client.FetchHomework` 将日历中明确列出的事件与评分状态关联，再按事件 ID 去重。
已选日历事件接口提供标题、课程和日期文本，无评分关联。
按接口选择解码器，确认日期格式前保留原文。
[作业读取实现](../school/client.go) · [响应测试样例](../ustc/testdata/blackboard_cases.json)

用 `school.Client.CheckBlackboard` 或 `school/portal.Client.CheckBlackboard` 检查能否读取日历索引。
代理登录先于应用登录，过程中可能出现应用登录页。
最终返回的日历索引须包含可解析的日历数组，显式的空数组也算通过。
[登录测试](../school/browser_test.go) · [日历检查测试](../school/portal/academic_test.go)
