package copilot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const defaultGitHubClientID = "Iv1.b507a08c87ecfe98"

var GitHubOAuthURL = "https://github.com"

type StartedFlow struct {
	DeviceCode              string `json:"deviceCode"`
	UserCode                string `json:"userCode"`
	VerificationURI         string `json:"verificationUri"`
	VerificationURIComplete string `json:"verificationUriComplete"`
	ExpiresInSeconds        int64  `json:"expiresInSeconds"`
	IntervalSeconds         int64  `json:"intervalSeconds"`
	StartedAtMS             int64  `json:"startedAtMs"`
}

type PollResultKind string

const (
	PollSuccess  PollResultKind = "success"
	PollContinue PollResultKind = "continue"
	PollFail     PollResultKind = "fail"
)

type PollResult struct {
	Kind           PollResultKind
	Token          string
	NextIntervalMS int64
	Reason         string
}

func githubClientID() string {
	if v := strings.TrimSpace(os.Getenv("OMP_GITHUB_CLIENT_ID")); v != "" {
		return v
	}
	return defaultGitHubClientID
}

func StartDeviceFlow(ctx context.Context) (StartedFlow, error) {
	values := url.Values{}
	values.Set("client_id", githubClientID())
	values.Set("scope", "read:user")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, GitHubOAuthURL+"/login/device/code", strings.NewReader(values.Encode()))
	if err != nil {
		return StartedFlow{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return StartedFlow{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return StartedFlow{}, ApiError{Status: resp.StatusCode}
	}
	var out struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int64  `json:"expires_in"`
		Interval                int64  `json:"interval"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return StartedFlow{}, err
	}
	if out.Interval <= 0 {
		out.Interval = 5
	}
	return StartedFlow{DeviceCode: out.DeviceCode, UserCode: out.UserCode, VerificationURI: out.VerificationURI, VerificationURIComplete: out.VerificationURIComplete, ExpiresInSeconds: out.ExpiresIn, IntervalSeconds: out.Interval, StartedAtMS: time.Now().UnixMilli()}, nil
}

func PollToken(ctx context.Context, flow StartedFlow) (PollResult, error) {
	values := url.Values{}
	values.Set("client_id", githubClientID())
	values.Set("device_code", flow.DeviceCode)
	values.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, GitHubOAuthURL+"/login/oauth/access_token", strings.NewReader(values.Encode()))
	if err != nil {
		return PollResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := HTTPClient.Do(req)
	if err != nil {
		return PollResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return PollResult{}, ApiError{Status: resp.StatusCode}
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return PollResult{}, err
	}
	return HandlePollResponse(payload.Error, payload.AccessToken, flow.IntervalSeconds*1000), nil
}

func HandlePollResponse(errCode, accessToken string, intervalMS int64) PollResult {
	switch {
	case accessToken != "":
		return PollResult{Kind: PollSuccess, Token: accessToken}
	case errCode == "authorization_pending":
		return PollResult{Kind: PollContinue, NextIntervalMS: intervalMS}
	case errCode == "slow_down":
		return PollResult{Kind: PollContinue, NextIntervalMS: intervalMS + 5000}
	case errCode == "expired_token":
		return PollResult{Kind: PollFail, Reason: "Device code expired"}
	case errCode == "access_denied":
		return PollResult{Kind: PollFail, Reason: "Authorization denied by user"}
	default:
		return PollResult{Kind: PollFail, Reason: "Unexpected error: " + errCode}
	}
}
