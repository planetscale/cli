package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/planetscale/cli/internal/cmdutil"
	"github.com/planetscale/cli/internal/config"
	"github.com/planetscale/cli/internal/dpop"
	"github.com/planetscale/cli/internal/mock"
	"github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func TestBuildAuthCheckResponseNoAuth(t *testing.T) {
	ch := &cmdutil.Helper{
		Config: &config.Config{BaseURL: "https://api.example.com/v1"},
	}
	resp := buildAuthCheckResponse(t.Context(), ch, true)
	if resp.Authenticated {
		t.Fatal("expected unauthenticated")
	}
	if resp.Status != "action_required" {
		t.Fatalf("status = %q", resp.Status)
	}
	if len(resp.Issues) == 0 || resp.Issues[0].Code != "NO_AUTH" {
		t.Fatalf("issues = %#v", resp.Issues)
	}
}

func TestLoginPendingMessage(t *testing.T) {
	if got := loginPendingMessage(true); got != "Approve access in the browser to continue" {
		t.Fatalf("browser opened message = %q", got)
	}
	if got := loginPendingMessage(false); got != "Open verification_url in a browser and approve access to continue" {
		t.Fatalf("browser closed message = %q", got)
	}
}

func TestConfiguredOrganization(t *testing.T) {
	ch := &cmdutil.Helper{
		Config: &config.Config{Organization: "from-flag"},
	}
	if got := configuredOrganization(ch); got != "from-flag" {
		t.Fatalf("org = %q", got)
	}
}

func TestAuthCheckExitCode(t *testing.T) {
	if err := authCheckExitCode(AuthCheckResponse{Status: "ok"}); err != nil {
		t.Fatalf("ok status: %v", err)
	}
	if err := authCheckExitCode(AuthCheckResponse{Status: "action_required", Authenticated: true}); err == nil {
		t.Fatal("expected non-zero exit for action_required")
	}
}

func TestInvalidAuthIssueAndNextStepsServiceToken(t *testing.T) {
	issue, nextSteps := invalidAuthIssueAndNextSteps("service_token")
	if issue.Code != "SERVICE_TOKEN_INVALID" {
		t.Fatalf("code = %q", issue.Code)
	}
	if len(nextSteps) != 1 || nextSteps[0] != cmdutil.AgentAuthCheckCmd() {
		t.Fatalf("next steps = %#v", nextSteps)
	}
}

func TestInvalidAuthIssueAndNextStepsOAuth(t *testing.T) {
	issue, nextSteps := invalidAuthIssueAndNextSteps("oauth")
	if issue.Code != "AUTH_INVALID" {
		t.Fatalf("code = %q", issue.Code)
	}
	if len(nextSteps) != 1 || nextSteps[0] != cmdutil.AgentAuthLoginCmd() {
		t.Fatalf("next steps = %#v", nextSteps)
	}
}

func TestFinishLoginErrorJSON(t *testing.T) {
	format := printer.JSON
	var out bytes.Buffer
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
	}
	ch.Printer.SetResourceOutput(&out)

	err := finishLoginErrorJSON(ch, "DEVICE_AUTH_FAILED", "Device authorization failed or timed out", errors.New("authorization pending"))
	if err == nil {
		t.Fatal("expected exit error")
	}
	var cmdErr *cmdutil.Error
	if !errors.As(err, &cmdErr) || !cmdErr.Handled {
		t.Fatalf("expected handled JSON error, got %v", err)
	}

	var resp LoginErrorResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("stdout json: %v", err)
	}
	if resp.Status != "error" {
		t.Fatalf("status = %q", resp.Status)
	}
	if len(resp.Issues) == 0 || resp.Issues[0].Code != "DEVICE_AUTH_FAILED" {
		t.Fatalf("issues = %#v", resp.Issues)
	}
}

func TestFinishLoginJSONOrgSetupFailure(t *testing.T) {
	format := printer.JSON
	var out bytes.Buffer
	ch := &cmdutil.Helper{
		Printer: printer.NewPrinter(&format),
	}
	ch.Printer.SetResourceOutput(&out)

	err := finishLoginJSON(ch, errors.New("org list unavailable"))
	if err == nil {
		t.Fatal("expected exit error")
	}
	var cmdErr *cmdutil.Error
	if !errors.As(err, &cmdErr) || !cmdErr.Handled {
		t.Fatalf("expected handled JSON error, got %v", err)
	}

	var resp LoginOKResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("stdout json: %v", err)
	}
	if resp.Status != "action_required" {
		t.Fatalf("status = %q", resp.Status)
	}
	if resp.Message == "Successfully logged in." {
		t.Fatalf("message = %q", resp.Message)
	}
	if len(resp.Issues) == 0 || resp.Issues[0].Code != "ORG_SETUP_FAILED" {
		t.Fatalf("issues = %#v", resp.Issues)
	}
}

func TestCheckCmdUnboundTokenWarnsInHumanAndJSON(t *testing.T) {
	run := func(format printer.Format) string {
		t.Helper()
		var out bytes.Buffer
		p := printer.NewPrinter(&format)
		p.SetHumanOutput(&out)
		p.SetResourceOutput(&out)
		ch := &cmdutil.Helper{
			Printer: p,
			Config: &config.Config{
				BaseURL:      "https://api.example.com/v1",
				Organization: "acme",
				AccessToken:  "unbound-token",
			},
			Client: func() (*planetscale.Client, error) {
				return &planetscale.Client{
					Organizations: &mock.OrganizationsService{
						ListFn: func(context.Context) ([]*planetscale.Organization, error) {
							return []*planetscale.Organization{{Name: "acme"}}, nil
						},
					},
				}, nil
			},
		}
		resp := buildAuthCheckResponse(t.Context(), ch, true)
		if err := renderAuthCheck(ch, resp); err != nil {
			t.Fatalf("renderAuthCheck (%v): %v", format, err)
		}
		return out.String()
	}

	human := run(printer.Human)
	if !strings.Contains(human, "Warning:") || !strings.Contains(human, "pscale auth login") {
		t.Fatalf("human output missing warning: %q", human)
	}

	rawJSON := run(printer.JSON)
	var resp AuthCheckResponse
	if err := json.Unmarshal([]byte(rawJSON), &resp); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}
	if resp.Status != "ok" || !resp.Authenticated {
		t.Fatalf("status=%q authenticated=%v", resp.Status, resp.Authenticated)
	}
	if len(resp.Warnings) != 1 || !strings.Contains(resp.Warnings[0], "pscale auth login") {
		t.Fatalf("warnings = %#v", resp.Warnings)
	}
}

func TestCheckCmdBoundTokenNoWarning(t *testing.T) {
	key, err := dpop.NewKey()
	if err != nil {
		t.Fatalf("dpop.NewKey: %v", err)
	}

	run := func(format printer.Format) string {
		t.Helper()
		var out bytes.Buffer
		p := printer.NewPrinter(&format)
		p.SetHumanOutput(&out)
		p.SetResourceOutput(&out)
		ch := &cmdutil.Helper{
			Printer: p,
			Config: &config.Config{
				BaseURL:      "https://api.example.com/v1",
				Organization: "acme",
				AccessToken:  "bound-token",
				DPoPKey:      key,
			},
			Client: func() (*planetscale.Client, error) {
				return &planetscale.Client{
					Organizations: &mock.OrganizationsService{
						ListFn: func(context.Context) ([]*planetscale.Organization, error) {
							return []*planetscale.Organization{{Name: "acme"}}, nil
						},
					},
				}, nil
			},
		}
		resp := buildAuthCheckResponse(t.Context(), ch, true)
		if err := renderAuthCheck(ch, resp); err != nil {
			t.Fatalf("renderAuthCheck (%v): %v", format, err)
		}
		return out.String()
	}

	human := run(printer.Human)
	if strings.Contains(human, "Warning:") {
		t.Fatalf("unexpected warning in human output: %q", human)
	}

	rawJSON := run(printer.JSON)
	if strings.Contains(rawJSON, `"warnings"`) {
		t.Fatalf("unexpected warnings key in JSON output: %q", rawJSON)
	}
}

func TestCheckCmdExplicitTokenNoWarning(t *testing.T) {
	var out bytes.Buffer
	format := printer.JSON
	p := printer.NewPrinter(&format)
	p.SetHumanOutput(&out)
	p.SetResourceOutput(&out)
	ch := &cmdutil.Helper{
		Printer: p,
		Config: &config.Config{
			BaseURL:      "https://api.example.com/v1",
			Organization: "acme",
			AccessToken:  "explicit-token",
		},
		Client: func() (*planetscale.Client, error) {
			return &planetscale.Client{
				Organizations: &mock.OrganizationsService{
					ListFn: func(context.Context) ([]*planetscale.Organization, error) {
						return []*planetscale.Organization{{Name: "acme"}}, nil
					},
				},
			}, nil
		},
	}
	cmd := CheckCmd(ch)
	cmd.SetContext(t.Context())
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(out.String(), `"warnings"`) {
		t.Fatalf("unexpected warnings for explicit token: %q", out.String())
	}
}
