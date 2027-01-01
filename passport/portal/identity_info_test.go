package portal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	inspectionToken       = "synthetic-portal-token"
	inspectionUser        = `{"objectId":"fixture-person","username":"student-one"}`
	inspectionUnder       = `{"identityId":"fixture-undergrad","identityCategoryCode":"02","value":"student-two"}`
	inspectionGrad        = `{"identityId":"fixture-person","identityCategoryCode":"03","value":"STUDENT-ONE"}`
	unsupportedIdentities = `{"identityId":"fixture-person","identityCategoryCode":"03"},` +
		`{"identityId":"fixture-person","identityCategoryCode":"other","value":"student-one"}`
)

func TestInspectIdentity(t *testing.T) {
	for _, tc := range []struct {
		name       string
		identities string
		current    string
		available  []string
	}{
		{"both categories in order", inspectionGrad + "," + inspectionUnder, "graduate", []string{"undergraduate", "graduate"}},
		{"both roles match", inspectionGrad + "," + strings.Replace(inspectionGrad, `"03"`, `"02"`, 1), "", []string{"undergraduate", "graduate"}},
		{"duplicate category", inspectionGrad + "," + inspectionGrad + "," + inspectionUnder, "", []string{"undergraduate"}},
		{"different account", strings.Replace(inspectionGrad, "STUDENT-ONE", "student-three", 1), "", []string{"graduate"}},
		{"different object", strings.Replace(inspectionGrad, "fixture-person", "fixture-other", 1), "", []string{"graduate"}},
		{"unusable records", unsupportedIdentities, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := identityInspectionTransport(t, tc.identities, "")
			info, err := InspectIdentity(t.Context(), transport, inspectionToken)
			if err != nil {
				t.Fatal(err)
			}
			if info.Current != tc.current || !slices.Equal(info.Available, tc.available) {
				t.Fatal("unexpected current or available categories")
			}
			output, err := json.Marshal(info)
			if err != nil {
				t.Fatal(err)
			}
			lowerOutput := strings.ToLower(string(output))
			for _, private := range []string{"fixture-person", "fixture-undergrad", "student-one", "student-two", inspectionToken} {
				if strings.Contains(lowerOutput, private) {
					t.Fatal("inspection exposed identity or credential details")
				}
			}
		})
	}
}

func TestInspectIdentityAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	transport := roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("canceled lookup sent a request")
		return nil, ErrTransport
	})
	if _, err := InspectIdentity(ctx, transport, inspectionToken); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled lookup did not return the context error")
	}
}

func TestInspectIdentityRejectedSession(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want error
	}{
		{"external redirect", ErrTransport},
		{"expired session", ErrSession},
		{"no session cookie", ErrSession},
		{"missing final request", ErrResponse},
		{"missing final URL", ErrResponse},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			info, err := InspectIdentity(t.Context(), identityInspectionTransport(t, inspectionGrad, tc.mode), inspectionToken)
			if !errors.Is(err, tc.want) || info.Current != "" || len(info.Available) != 0 {
				t.Fatal("identity inspection did not reject the session")
			}
			if strings.Contains(err.Error(), inspectionToken) || strings.Contains(err.Error(), "fixture-person") || strings.Contains(err.Error(), "outside.invalid") {
				t.Fatal("inspection error discloses request or identity details")
			}
		})
	}
}

func identityInspectionTransport(t *testing.T, identities, mode string) roundTrip {
	t.Helper()
	return func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.Header.Get("Referer") != "" {
			t.Fatal("inspection made an unexpected request")
		}
		resp := &http.Response{Request: r, StatusCode: http.StatusOK, Header: make(http.Header)}
		var body string
		switch r.URL.Host + r.URL.Path {
		case "i.ustc.edu.cn/common/direct-third-url":
			if r.URL.Query().Get("token") != inspectionToken || r.Header.Get("Cookie") != "" {
				t.Fatal("inspection did not start an independent session")
			}
			resp.StatusCode = http.StatusFound
			resp.Header.Set("Location", Origin+"/gate/cas-success")
			if mode == "external redirect" {
				resp.Header.Set("Location", "https://outside.invalid/")
			}
		case "id.ustc.edu.cn/gate/cas-success":
			if mode != "no session cookie" {
				resp.Header.Set("Set-Cookie", "SOURCEID_TGC=synthetic; Path=/cas/; Secure; HttpOnly")
			}
			switch mode {
			case "missing final request":
				resp.Request = nil
			case "missing final URL":
				resp.Request = &http.Request{}
			}
		case "id.ustc.edu.cn/gate/getUser":
			body = inspectionUser
			if mode == "expired session" {
				resp.StatusCode = http.StatusUnauthorized
			}
		case "id.ustc.edu.cn/cas/api/user/identity/find/fixture-person":
			if mode != "" || r.Header.Get("Cookie") != "SOURCEID_TGC=synthetic" {
				t.Fatal("inspection read identities without a valid session")
			}
			body = `{"code":200,"data":{"identities":[` + identities + `]}}`
		default:
			t.Fatal("inspection requested an unexpected host or path")
		}
		resp.Body = io.NopCloser(strings.NewReader(body))
		return resp, nil
	}
}
