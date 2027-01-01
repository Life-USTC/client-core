# CAS and service protocols

USTC CAS establishes school sessions. Callers choose credentials, keep
authentication state private and handle reauthorization when required.
[School sign-in](../school/browser.go) · [Browser flow](../passport)

## HTTP form flow

Pass the final response URL to `ParseCASLoginPage`. A redirect to the
expected service may indicate an existing session. Confirm access with a
service read. An OTP challenge requires an authenticator that can complete
it. Keep credentials and authentication URLs out of logs.
[HTTP flow](../ustc/cas.go) · [Synthetic form fixtures](../ustc/testdata/cas_cases.json)

## Browser and legacy service flow

The native Blackboard link parsers return navigation candidates from the
first anchor. Validate the resolved destination before following it. CAS
page detection reflects navigation state.
[Legacy helpers](../ustc/cas_native.go) · [Navigation fixtures](../ustc/testdata/cas_native_cases.json)

## Portal-token HTTP authentication

Supply an existing portal token and an explicit `undergraduate` or
`graduate` identity. Use a fresh cookie jar for each independent
authorization. When either portal field is set, `school.Client` selects
portal authorization and returns any error from that path. Check that
the selected `Program` matches the intended academic endpoints.
[Portal authenticator](../passport/portal/http.go) · [School client](../school/browser.go)

A selected identity must be unique. Verify it with an authenticated
service query so it includes the principal used by the downstream service.
[Identity and session tests](../passport/portal/http_test.go)

For `ustc-passport portal`, use private newline-delimited JSON pipes and
execute one HTTP hop per `request`. During authorization Core owns redirect
handling and the cookie jar. Honor the supplied `Cookie` header, including
its absence. The host can retain response cookies for later service
requests. Enforce the configured deadline at the host and terminate the
helper on cancellation. Keep request URLs and both pipes out of logs.
[Wire protocol](../cmd/ustc-passport/portal.go) · [Protocol tests](../cmd/ustc-passport/portal_test.go)
