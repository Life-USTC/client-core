package collector

import (
	"net/http"
	"strings"
	"testing"
)

func TestBlackboardGatewayLogin(t *testing.T) {
	const next = "next=mock&mode=guest"
	for _, test := range []struct {
		name, page, source string
	}{
		{
			"relative link",
			BlackboardOrigin + "/nginx_auth/?mock=entry",
			`<a href="/help">帮助</a><a href="login.php?next=mock&amp;mode=guest"> <strong>登录</strong> </a>`,
		},
		{
			"absolute link",
			BlackboardOrigin + "/nginx_auth",
			`<a href="https://www.bb.ustc.edu.cn/nginx_auth/login.php?next=mock&amp;mode=guest">登录</a>`,
		},
		{
			"document base",
			BlackboardOrigin + "/nginx_auth/index",
			`<base href="/nginx_auth/"><a href="login.php?next=mock&amp;mode=guest">登录</a>`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := blackboardTestArgs(t, map[string]any{"url": test.page, "html": test.source})
			link, err := Decide("blackboard.gateway_login", input)
			if err != nil || link != BlackboardOrigin+blackboardGatewayLoginPath+"?"+next {
				t.Fatalf("unexpected gateway login result: %v, %v", link, err)
			}
		})
	}
}

func TestBlackboardGatewayLoginRejectsUntrustedInputs(t *testing.T) {
	const page = BlackboardOrigin + "/nginx_auth/?next=gate-marker"
	const validLink = `<a href="/nginx_auth/login.php?next=link-marker">登录</a>`
	for _, test := range []struct {
		name, page, source string
	}{
		{"foreign gate", "https://outside.invalid/nginx_auth/?next=gate-marker", validLink},
		{"gate userinfo", "https://user@www.bb.ustc.edu.cn/nginx_auth/?next=gate-marker", validLink},
		{"gate port", BlackboardOrigin + ":8443/nginx_auth/?next=gate-marker", validLink},
		{"other gate route", BlackboardOrigin + "/nginx_authentication/?next=gate-marker", validLink},
		{"missing anchor", page, `<form action="/nginx_auth/login.php?next=link-marker"><button>登录</button></form>`},
		{"missing href", BlackboardOrigin + "/nginx_auth/login.php?next=gate-marker", `<a>登录</a>`},
		{"ambiguous anchors", page, validLink + validLink},
		{"unsafe second anchor", page, validLink + `<a href="https://outside.invalid/?next=link-marker">登录</a>`},
		{"external anchor", page, `<a href="//outside.invalid/nginx_auth/login.php?next=link-marker">登录</a>`},
		{"insecure anchor", page, `<a href="http://www.bb.ustc.edu.cn/nginx_auth/login.php?next=link-marker">登录</a>`},
		{"alternate school host", page, `<a href="https://passport.ustc.edu.cn/nginx_auth/login.php?next=link-marker">登录</a>`},
		{"anchor credentials", page, `<a href="https://user@www.bb.ustc.edu.cn/nginx_auth/login.php?next=link-marker">登录</a>`},
		{"anchor port", page, `<a href="https://www.bb.ustc.edu.cn:8443/nginx_auth/login.php?next=link-marker">登录</a>`},
		{"similar route", page, `<a href="/nginx_auth/login.php.extra?next=link-marker">登录</a>`},
		{"encoded route", page, `<a href="/nginx_auth/%6cogin.php?next=link-marker">登录</a>`},
		{"other label", page, `<a href="/nginx_auth/login.php?next=link-marker">进入</a>`},
		{"outside base", page, `<base href="https://outside.invalid/nginx_auth/"><a href="login.php?next=link-marker">登录</a>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := blackboardTestArgs(t, map[string]any{"url": test.page, "html": test.source})
			link, err := Decide("blackboard.gateway_login", input)
			if err == nil || link != "" {
				t.Fatal("untrusted input yielded a gateway login link")
			}
			if strings.Contains(err.Error(), "gate-marker") || strings.Contains(err.Error(), "link-marker") {
				t.Fatal("gateway error disclosed its input")
			}
		})
	}
}

func TestBlackboardGatewayComplete(t *testing.T) {
	for _, test := range []struct {
		url    string
		status int
		want   bool
	}{
		{BlackboardOrigin + "/", http.StatusOK, true},
		{BlackboardOrigin + "/webapps/portal/frameset.jsp", http.StatusOK, true},
		{BlackboardOrigin + "/", http.StatusUnauthorized, false},
		{BlackboardOrigin + "/", http.StatusFound, false},
		{BlackboardOrigin + "/nginx_auth", http.StatusOK, false},
		{BlackboardOrigin + "/nginx_auth/login.php", http.StatusOK, false},
		{BlackboardOrigin + "/portal/../%6eginx_auth/login.php", http.StatusOK, false},
		{BlackboardOrigin + ":8443/", http.StatusOK, false},
		{"https://user@www.bb.ustc.edu.cn/", http.StatusOK, false},
		{"https://www.bb.ustc.edu.cn.invalid/", http.StatusOK, false},
		{"http://www.bb.ustc.edu.cn/", http.StatusOK, false},
		{"https://id.ustc.edu.cn/cas/login", http.StatusOK, false},
	} {
		input := blackboardTestArgs(t, map[string]any{"url": test.url, "status": test.status})
		got, err := Decide("blackboard.gateway_complete", input)
		if err != nil || got != test.want {
			t.Errorf("completion for %s with status %d = %v, %v, want %t", test.url, test.status, got, err, test.want)
		}
	}
}

func TestBlackboardGatewayRedirectOrigins(t *testing.T) {
	for _, test := range []struct {
		url  string
		want bool
	}{
		{BlackboardOrigin + "/nginx_auth/login.php", true},
		{"https://id.ustc.edu.cn/cas/login", true},
		{"https://passport.ustc.edu.cn/login", true},
		{"https://catalog.ustc.edu.cn/", false},
		{"https://www.bb.ustc.edu.cn.invalid/", false},
		{"https://user@www.bb.ustc.edu.cn/", false},
		{BlackboardOrigin + ":8443/", false},
		{"http://www.bb.ustc.edu.cn/", false},
	} {
		input := blackboardTestArgs(t, map[string]any{"service": blackboardHost, "target": test.url})
		got, err := Decide("passport.redirect", input)
		if err != nil || got != test.want {
			t.Errorf("redirect to %s = %v, %v, want %t", test.url, got, err, test.want)
		}
	}
}
