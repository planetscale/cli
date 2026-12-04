package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/benbjohnson/clock"
	"github.com/hashicorp/go-cleanhttp"
	"github.com/planetscale/cli/internal/dpop"
	"github.com/stretchr/testify/assert"
)

const (
	testClientID     = "some-client-id"
	testClientSecret = "some-client-secret"
	testToken        = "some-token"

	testAuthorizePayload    = "client_id=some-client-id&scope=read_databases+write_databases+read_user+read_organization"
	testRequestTokenPayload = "client_id=some-client-id&device_code=deadbeef&grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code"
)

func TestVerifyDevice(t *testing.T) {
	tests := []struct {
		desc          string
		deviceCodeRes string
		errExpected   bool
		want          *DeviceVerification
	}{
		{
			desc: "returns device verification when authentication is successful",
			deviceCodeRes: `{
			"device_code": "some_device_code",
			"user_code": "1234567",
			"verification_uri": "http://example.com/device",
			"verification_uri_complete": "http://example.com/device?user_code=1234567",
			"expires_in": 1800,
			"interval": 5
			}`,
			want: &DeviceVerification{
				VerificationCompleteURL: "http://example.com/device?user_code=1234567",
				VerificationURL:         "http://example.com/device",
				DeviceCode:              "some_device_code",
				UserCode:                "1234567",
				CheckInterval:           time.Second * 5,
				ExpiresAt:               clock.NewMock().Now().Add(time.Duration(1800) * time.Second),
			},
		},
		{
			desc: "returns device verification with check interval of 5 seconds when interval is 0",
			deviceCodeRes: `{
			"device_code": "some_device_code",
			"user_code": "1234567",
			"verification_uri": "http://example.com/device",
			"verification_uri_complete": "http://example.com/device?user_code=1234567",
			"expires_in": 1800,
			"interval": 0
			}`,
			want: &DeviceVerification{
				VerificationCompleteURL: "http://example.com/device?user_code=1234567",
				VerificationURL:         "http://example.com/device",
				DeviceCode:              "some_device_code",
				UserCode:                "1234567",
				CheckInterval:           time.Second * 5,
				ExpiresAt:               clock.NewMock().Now().Add(time.Duration(1800) * time.Second),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/oauth/authorize_device", func(w http.ResponseWriter, r *http.Request) {
				// HTTP handlers run in goroutines, thus we cannot use t.Fatal.
				// See: https://pkg.go.dev/testing#T.FailNow.
				payload, err := io.ReadAll(r.Body)
				if err != nil {
					panicf("failed to read request body: %v", err)
				}

				assert.Equal(t, testAuthorizePayload, string(payload))
				if _, err := io.WriteString(w, tt.deviceCodeRes); err != nil {
					panicf("failed to write response bytes: %v", err)
				}
			})

			srv := httptest.NewServer(mux)
			defer srv.Close()

			mockClock := clock.NewMock()
			authenticator, err := New(cleanhttp.DefaultClient(), testClientID, testClientSecret, SetBaseURL(srv.URL), WithMockClock(mockClock))
			if err != nil {
				t.Fatalf("error creating client: %v", err)
			}

			got, err := authenticator.VerifyDevice(context.TODO())
			if err != nil {
				if tt.errExpected {
					// TODO(iheanyi): Assert error responses and stuff here.
				} else {
					t.Fatalf("unexpected error verifying device: %v", err)
				}
			}

			assert.Equal(t, tt.want, got, "unexpected device verification")
		})
	}
}

func TestGetAccessTokenForDevice(t *testing.T) {
	tests := []struct {
		desc        string
		tokenRes    string
		errExpected bool
	}{
		{
			desc:     "first try success",
			tokenRes: `{"access_token": "some-token", "token_type": "DPoP"}`,
		},
		// TODO(mdlayher): additional test cases:
		//   - successful token fetch after a single retry
		//   - authentication timeout due to clock elapsing ExpiresAt time
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
				// HTTP handlers run in goroutines, thus we cannot use t.Fatal.
				// See: https://pkg.go.dev/testing#T.FailNow.
				payload, err := io.ReadAll(r.Body)
				if err != nil {
					panicf("failed to read request body: %v", err)
				}

				assert.Equal(t, testRequestTokenPayload, string(payload))

				var claims struct{ HTM, HTU string }
				parts := strings.Split(r.Header.Get("DPoP"), ".")
				if len(parts) == 3 {
					if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
						_ = json.Unmarshal(b, &claims)
					}
				}
				assert.Equal(t, http.MethodPost, claims.HTM)
				assert.True(t, strings.HasSuffix(claims.HTU, "/oauth/token"), "unexpected htu %q", claims.HTU)

				if _, err := io.WriteString(w, tt.tokenRes); err != nil {
					panicf("failed to write response bytes: %v", err)
				}
			})

			srv := httptest.NewServer(mux)
			defer srv.Close()

			key, err := dpop.NewKey()
			if err != nil {
				t.Fatalf("error creating DPoP key: %v", err)
			}

			mockClock := clock.NewMock()
			authenticator, err := New(cleanhttp.DefaultClient(), testClientID, testClientSecret, SetBaseURL(srv.URL), WithMockClock(mockClock), WithDPoPKey(key))
			if err != nil {
				t.Fatalf("error creating client: %v", err)
			}

			got, err := authenticator.GetAccessTokenForDevice(context.TODO(), DeviceVerification{
				// TODO(mdlayher): parameterize as necessary for future test
				// cases. For now hardcoding is good enough, and we especially
				// don't want to wait a long time for the CheckInterval to
				// elapse for unit tests.
				DeviceCode:    "deadbeef",
				CheckInterval: 10 * time.Millisecond,
			})
			if err != nil {
				t.Fatalf("unexpected error getting access token: %v", err)
			}

			assert.Equal(t, testToken, got.AccessToken, "unexpected device token")
			assert.Equal(t, "DPoP", got.TokenType)
		})
	}
}

func TestGetAccessTokenForDeviceRejectsEmptyToken(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"token_type": "DPoP"}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	authenticator, err := New(cleanhttp.DefaultClient(), testClientID, testClientSecret, SetBaseURL(srv.URL), WithMockClock(clock.NewMock()))
	if err != nil {
		t.Fatalf("error creating client: %v", err)
	}

	got, err := authenticator.GetAccessTokenForDevice(context.TODO(), DeviceVerification{
		DeviceCode:    "deadbeef",
		CheckInterval: 10 * time.Millisecond,
	})
	assert.Nil(t, got)
	assert.ErrorContains(t, err, "did not include an access token")
}

func TestGetAccessTokenForDeviceSignsRedirect(t *testing.T) {
	var htus []string
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		htus = append(htus, dpopHTU(r))
		http.Redirect(w, r, "/oauth/v2/token", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/oauth/v2/token", func(w http.ResponseWriter, r *http.Request) {
		htus = append(htus, dpopHTU(r))
		_, _ = io.WriteString(w, `{"access_token": "some-token", "token_type": "DPoP"}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	key, err := dpop.NewKey()
	if err != nil {
		t.Fatalf("error creating DPoP key: %v", err)
	}
	authenticator, err := New(cleanhttp.DefaultClient(), testClientID, testClientSecret, SetBaseURL(srv.URL), WithMockClock(clock.NewMock()), WithDPoPKey(key))
	if err != nil {
		t.Fatalf("error creating client: %v", err)
	}

	_, err = authenticator.GetAccessTokenForDevice(context.TODO(), DeviceVerification{
		DeviceCode:    "deadbeef",
		CheckInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("unexpected error getting access token: %v", err)
	}
	assert.Equal(t, []string{srv.URL + "/oauth/token", srv.URL + "/oauth/v2/token"}, htus)
}

func dpopHTU(r *http.Request) string {
	var claims struct{ HTU string }
	parts := strings.Split(r.Header.Get("DPoP"), ".")
	if len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			_ = json.Unmarshal(b, &claims)
		}
	}
	return claims.HTU
}

func TestGetAccessTokenForDeviceTerminalErrors(t *testing.T) {
	// The server can attach a generic error_description to every device-flow
	// error, so the message must come from the error code.
	const genericDescription = "The authorization server encountered an unexpected condition which prevented it from fulfilling the request."

	tests := []struct {
		code string
		want string
	}{
		{
			code: "expired_token",
			want: "the confirmation code expired before it was approved; run 'pscale auth login' again",
		},
		{
			code: "access_denied",
			want: "the login request was denied in the browser",
		},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				if _, err := fmt.Fprintf(w, `{"error": %q, "error_description": %q}`, tt.code, genericDescription); err != nil {
					panicf("failed to write response bytes: %v", err)
				}
			})

			srv := httptest.NewServer(mux)
			defer srv.Close()

			authenticator, err := New(cleanhttp.DefaultClient(), testClientID, testClientSecret, SetBaseURL(srv.URL), WithMockClock(clock.NewMock()))
			if err != nil {
				t.Fatalf("error creating client: %v", err)
			}

			_, err = authenticator.GetAccessTokenForDevice(context.TODO(), DeviceVerification{
				DeviceCode:    "deadbeef",
				CheckInterval: 10 * time.Millisecond,
			})

			var errRes *ErrorResponse
			if !errors.As(err, &errRes) {
				t.Fatalf("expected an ErrorResponse, got %v", err)
			}
			assert.Equal(t, tt.code, errRes.ErrorCode)
			assert.EqualError(t, err, tt.want)
		})
	}
}

func panicf(format string, a ...any) {
	panic(fmt.Sprintf(format, a...))
}
