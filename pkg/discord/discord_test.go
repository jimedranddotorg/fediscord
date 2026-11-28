package discord

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSanitizeToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{
			name:  "plain token",
			input: "abc.def.ghi",
			want:  "abc.def.ghi",
		},
		{
			name:  "strips whitespace and matching double quotes",
			input: `  "abc.def.ghi"  `,
			want:  "abc.def.ghi",
		},
		{
			name:  "strips matching single quotes",
			input: `'abc.def.ghi'`,
			want:  "abc.def.ghi",
		},
		{
			name:    "rejects empty token",
			input:   "   ",
			wantErr: ErrEmptyToken,
		},
		{
			name:    "rejects bot prefix",
			input:   "Bot abc.def.ghi",
			wantErr: ErrBotTokenUnsupported,
		},
		{
			name:    "rejects internal spaces",
			input:   "abc def",
			wantErr: ErrInvalidTokenFormat,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := SanitizeToken(tt.input)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("SanitizeToken(%q) error = %v, want %v", tt.input, err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("SanitizeToken(%q) unexpected error: %v", tt.input, err)
			}

			if got != tt.want {
				t.Fatalf("SanitizeToken(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestClient_GenerateConnectionURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		statusCode int
		body       string
		wantURL    string
		wantErr    bool
		wantStatus int
	}{
		{
			name:       "returns valid authorization url",
			statusCode: http.StatusOK,
			body:       `{"url":"https://fe.disroot.org/oauth/authorize?client_id=123"}`,
			wantURL:    "https://fe.disroot.org/oauth/authorize?client_id=123",
		},
		{
			name:       "401 unauthorized parses discord message",
			statusCode: http.StatusUnauthorized,
			body:       `{"message":"401: Unauthorized","code":0}`,
			wantErr:    true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "429 rate limited parses retry_after",
			statusCode: http.StatusTooManyRequests,
			body:       `{"message":"You are being rate limited.","retry_after":2.5}`,
			wantErr:    true,
			wantStatus: http.StatusTooManyRequests,
		},
		{
			name:       "empty url returns error",
			statusCode: http.StatusOK,
			body:       `{"url":""}`,
			wantErr:    true,
		},
		{
			name:       "non-https url rejected",
			statusCode: http.StatusOK,
			body:       `{"url":"javascript:alert(1)"}`,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("authorization") != "user-token-123" {
					t.Errorf("unexpected authorization header: %q", r.Header.Get("authorization"))
				}
				if gotHandle := r.URL.Query().Get("handle"); gotHandle != "@alice@fe.disroot.org" {
					t.Errorf("query handle = %q, want @alice@fe.disroot.org", gotHandle)
				}
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			client := NewClient(ClientConfig{
				AuthorizeURL: srv.URL,
				HTTPClient:   srv.Client(),
				UserAgent:    "fediscord-test",
			})

			got, err := client.GenerateConnectionURL(t.Context(), "alice@fe.disroot.org", `"user-token-123"`)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got url %q", got)
				}
				if tt.wantStatus != 0 {
					apiErr, ok := errors.AsType[*APIError](err)
					if !ok {
						t.Fatalf("expected *APIError, got %T (%v)", err, err)
					}
					if apiErr.StatusCode != tt.wantStatus {
						t.Fatalf("StatusCode = %d, want %d", apiErr.StatusCode, tt.wantStatus)
					}
					if tt.wantStatus == http.StatusTooManyRequests && !strings.Contains(err.Error(), "2.5s") {
						t.Fatalf("expected retry_after in error string, got %q", err.Error())
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.wantURL {
				t.Fatalf("GenerateConnectionURL = %q, want %q", got, tt.wantURL)
			}
		})
	}
}
