# 本科生成绩与考试

JW 的成绩和考试有多种数据格式，字段类型、缺失值和排序规则各不相同。请根据源数据选择解析器。
[成绩与考试测试样例](../ustc/testdata/academic_cases.json)

## 成绩

`ParseNumericScores` 接收数值字段和学期名称映射，缺失的绩点默认为零。
`ParseScalarScores` 保留原始顺序，遇到缺失或无法解析的绩点时留空。合并两种格式时保留这一区别。学分可默认为零。
[成绩解析器](../ustc/scores.go)

## 考试

`ParseExamStatusTable` 解析 JW 的考试表，地点、座位和状态均可省略。
`ParseExamRoomTable` 解析八列表格，教室、教学楼和校区分别存储。
在调用方明确如何处理日期前，保留原始日期文本，包括日期未知的情况。
目录接口返回的 JSON 考试数据使用单独的解码器。
[考试解析器](../ustc/exams.go)
