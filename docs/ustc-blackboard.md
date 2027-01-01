# Blackboard homework parsing

Use `school.Client.FetchHomework` to join explicit calendar events with grade
statuses. It deduplicates by event ID after the join. The selected-events
endpoint supplies title, course and date text without grade associations.
Choose the decoder for the endpoint and keep the date text until its format
is known.
[Homework reader](../school/client.go) · [Response fixtures](../ustc/testdata/blackboard_cases.json)

Use `school.Client.CheckBlackboard` or `school/portal.Client.CheckBlackboard`
to verify access to the calendar index. Proxy sign-in precedes application
sign-in, so an intermediate application login page can be expected. The
final calendar index must contain a readable calendar array. An explicit
empty array passes the check.
[Login tests](../school/browser_test.go) · [Calendar check tests](../school/portal/academic_test.go)
