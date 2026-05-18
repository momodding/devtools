package copilot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStartDeviceFlow(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login/device/code" {
			t.Fatalf("path %s", r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "application/x-www-form-urlencoded") {
			t.Fatalf("bad content type %s", ct)
		}
		_, _ = w.Write([]byte(`{"device_code":"dev","user_code":"ABCD-EFGH","verification_uri":"https://github.com/login/device","verification_uri_complete":"https://github.com/login/device?user_code=ABCD-EFGH","expires_in":900,"interval":5}`))
	}))
	defer ts.Close()
	old := GitHubOAuthURL
	GitHubOAuthURL = ts.URL
	defer func() { GitHubOAuthURL = old }()

	flow, err := StartDeviceFlow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if flow.DeviceCode != "dev" || flow.UserCode != "ABCD-EFGH" {
		t.Fatalf("unexpected flow %+v", flow)
	}
}

func TestPollTokenStates(t *testing.T) {
	respBody := `{"error":"authorization_pending"}`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login/oauth/access_token" {
			t.Fatalf("path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(respBody))
	}))
	defer ts.Close()
	old := GitHubOAuthURL
	GitHubOAuthURL = ts.URL
	defer func() { GitHubOAuthURL = old }()

	res, err := PollToken(context.Background(), StartedFlow{DeviceCode: "dev", IntervalSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != PollContinue || res.NextIntervalMS != 5000 {
		t.Fatalf("unexpected %+v", res)
	}
}
