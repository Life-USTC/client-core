# CAS and service protocols

The `ustc` helpers cover CAS form fields, browser state and service redirects.
Callers execute requests and provide credentials and session handling.
[Core #21](https://github.com/Life-USTC/client-core/issues/21) tracks the shared
protocol extraction.

## HTTP form flow

`CASJWLoginURL`, `CASBlackboardLoginURL` and `CASCatalogLoginURL` provide
service targets on the modern and legacy CAS hosts. `CASServiceLoginURL`
encodes the supplied YJS1 service URL using the Go query encoder.
`BlackboardNginxAuthLoginURL` uses a lowercase hexadecimal `next` target
inside the legacy CAS service request.

`ParseCASLoginPage` receives response bytes and the final HTTP request URL.
It reads the descendant text of the first `#login-croypto` and
`#login-page-flowkey` elements and trims whitespace. Missing fields on either
known login host cause a parse error. Missing fields on another host yield the
parsed page and `ErrCASAlreadyAuthenticated`. The case-insensitive host check
uses `URL.Host`. Supply the final nonnil response URL.

`CASLoginForm` takes that page and transient username and password strings.
It implements the service's Base64 key decoding and AES block encryption with
PKCS7 padding. The result has seven form fields (`username`, `password`,
`type`, `_eventId`, `geolocation`, `execution` and `croypto`). The helper
uses the supplied credentials for form construction and does not persist them.

`CheckCASLoginResult` accepts a case-insensitive match on the expected final
host. Otherwise it checks for an OTP challenge, then examines error selectors
in order, and finally reports a missing or unexpected final URL. A selector's
first matching element supplies the message after whitespace is collapsed.
A blank first element advances to the next selector. An OTP-required result
signals that the caller needs an authentication flow that can complete it.

## Browser and legacy service flow

The browser constants supply the login URL, cookie origin, AAS session URLs,
Blackboard legacy and completion URLs, and the two graduate app session URLs.
The Blackboard login constants preserve the corresponding URL encodings.

`NativeCASIsBrowserSuccess` receives the host and absolute URL string.
`NativeCASIsLoginPage` receives the host and path. They use case-sensitive
comparisons and prefixes. The caller supplies the parsed URL fields and
executes the next browser operation.

`ParseNativeBlackboardLoginLink` reads the first anchor, matches the literal
`login.php` prefix and adds the nginx-auth prefix.
`ParseNativeBlackboardFinalLink` reads the next page's first anchor and
keeps its raw href. Absence of an anchor returns nil. A present anchor with
no href or an empty href yields an empty candidate. Invalid UTF-8 yields an
empty document. The caller validates a candidate before navigation.

The synthetic `ustc/testdata/cas_cases.json` cases preserve fixed and nested
service URLs, form encoding, login classification and ordered errors.
`ustc/testdata/cas_native_cases.json` covers first-anchor extraction, URL
projection and legacy service markup. The form fixtures use synthetic
credentials and keys. Session acceptance requires a university service response.

## Portal-token HTTP authentication

`passport/portal.Authenticate` exchanges an existing `d.token` through the portal's
double-encoded `i.ustc.edu.cn/common/direct-third-url` entry and `ssoOauth` CAS
redirect, using a caller-owned HTTP client and an initially empty cookie jar.
It does not launch a browser, obtain passwords, or issue/renew portal tokens.

The school client selects this path when `Credentials.PortalToken` or
`Credentials.Identity` is present. Set `Identity` explicitly to `graduate` or
`undergraduate`; an empty/expired token or missing identity fails without
invoking a password/OTP/browser authenticator. Existing password-only callers
remain compatible. `Program` still selects data endpoints independently.

The flow requires exactly one linked identity in category `03` or `02`. If the
initial principal differs, it reads the frontend encryption policy, wraps the
protected identity-change request using the public frontend RSA key and a
fresh AES key, and supplies the frontend's CSRF headers. The resulting `ct` is
submitted as a one-time credential through `cas/login?autoLogin=true` after
logout. It then independently checks both `objectId` and `username`, and the
resulting CAS cookie, before obtaining service sessions. Gate requires an HTML
`Accept` header to initiate its OAuth login and maintains a separate `SESSION`
at `/gate/`. That session is discarded after identity switching so Gate verifies
the new CAS principal. An HTML success page
alone never establishes the identity.

`ustc-passport portal` uses newline-delimited JSON over private local pipes.
Input starts with `token`, `identity`, and `timeout_ms`. Each `request` action
contains `method`, `url`, multi-value `headers`, and a base64 `body`; its reply
contains `status`, multi-value `headers`, and a base64 `body`, or `error: true`.
The host executes one HTTP hop at a time and retains response cookies for later
service requests. During authentication, Core owns the cookie jar, redirect
checks and protocol transitions: the host must honor Core's `Cookie` header,
including its absence, without adding cookies from its own jar. A final `done`
message has an `error` only on failure. The host must enforce the timeout and
terminate the helper on cancellation. Never log either pipe or auth URLs.

Host request deadlines must respect that configured protocol budget, rather
than a shorter HTTP library default. A failed HTTP reply can include
`error_kind: "timeout"` with `error: true`. Core preserves the deadline error
and reports fixed protocol stages and HTTP status codes without copying
upstream URLs or response bodies. Transport errors, unexpected responses and
rejected sessions do not imply that the portal token has expired.

Identity switching submits the selected identity's account as the CAS username
and encrypts the one-time `ct` grant as the password. The grant must not be used
as the username: Gate can still return the correct identity in that case, while
downstream CAS services receive the grant instead of the account as principal.
Live acceptance must therefore include an authenticated service read, not just
Gate's `getUser` response.

The identity endpoint and encrypted envelope are based on the official frontend
code; offline fixtures exercise success and rejection, including full helper
integration. Live HTTP acceptance from an empty cookie jar verified graduate
identity switching, authenticated JW and Catalog reads, and Young activity and
encrypted directory requests. No browser or password fallback was used.

Young directory requests also use the public frontend's token-derived
AES-CBC/zero-padding query envelope, through `young.tree_request`. The caller can retain the referenced name projection and a hash of the original
response without persisting the protocol token.
