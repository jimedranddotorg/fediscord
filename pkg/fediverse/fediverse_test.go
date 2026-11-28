package fediverse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestValidateHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "basic handle without leading at",
			input: "jimedrand@fe.disroot.org",
			want:  "jimedrand@fe.disroot.org",
		},
		{
			name:  "strips leading at and whitespace",
			input: "  @alice@Mastodon.Social  ",
			want:  "alice@mastodon.social",
		},
		{
			name:  "allows hyphen and dot in username",
			input: "@jane-doe.dev@akkoma.example.org",
			want:  "jane-doe.dev@akkoma.example.org",
		},
		{
			name:  "allows leading underscore",
			input: "_bot@pleroma.site",
			want:  "_bot@pleroma.site",
		},
		{
			name:    "rejects empty handle",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "rejects consecutive dots in username",
			input:   "bad..name@mastodon.social",
			wantErr: true,
		},
		{
			name:    "rejects consecutive dots in domain",
			input:   "user@bad..com",
			wantErr: true,
		},
		{
			name:    "rejects multiple at signs",
			input:   "user@foo@bar.com",
			wantErr: true,
		},
		{
			name:    "rejects single label domain",
			input:   "user@localhost",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ValidateHandle(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidHandle) {
					t.Fatalf("ValidateHandle(%q) error = %v, want ErrInvalidHandle", tt.input, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("ValidateHandle(%q) unexpected error: %v", tt.input, err)
			}

			if got != tt.want {
				t.Fatalf("ValidateHandle(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestExtractInstance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "normal handle", input: "alice@Mastodon.Social", want: "mastodon.social"},
		{name: "leading at", input: "@bob@pleroma.site", want: "pleroma.site"},
		{name: "missing at", input: "invalid", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ExtractInstance(tt.input); got != tt.want {
				t.Fatalf("ExtractInstance(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestClient_CheckInstance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		statusCode  int
		body        string
		wantVersion string
		wantErr     error
	}{
		{
			name:        "compatible mastodon instance",
			statusCode:  http.StatusOK,
			body:        `{"uri":"mastodon.example","title":"Example","version":"4.3.2"}`,
			wantVersion: "4.3.2",
		},
		{
			name:       "incompatible misskey fork",
			statusCode: http.StatusOK,
			body:       `{"uri":"misskey.example","title":"Shark","version":"2025.1.0-sharkey"}`,
			wantErr:    ErrIncompatiblePlatform,
		},
		{
			name:       "non-2xx status",
			statusCode: http.StatusNotFound,
			body:       `{"error":"not found"}`,
			wantErr:    ErrInvalidInstanceResponse,
		},
		{
			name:       "html error page",
			statusCode: http.StatusOK,
			body:       `<html>bad gateway</html>`,
			wantErr:    ErrInvalidInstanceResponse,
		},
		{
			name:       "missing version field",
			statusCode: http.StatusOK,
			body:       `{"uri":"unknown.example"}`,
			wantErr:    ErrInvalidInstanceResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/instance" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				if r.Header.Get("User-Agent") == "" {
					t.Error("expected User-Agent header to be set")
				}
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			parsed, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatalf("url.Parse error: %v", err)
			}

			client := NewClient(ClientConfig{
				HTTPClient: srv.Client(),
				Scheme:     parsed.Scheme,
				UserAgent:  "fediscord-test",
			})

			// Override host resolution via custom dial/transport to map test.example -> test server.
			baseClient := srv.Client()
			baseTransport := baseClient.Transport
			client.httpClient = &http.Client{
				Transport: rewriteHostTransport{
					targetHost: parsed.Host,
					base:       baseTransport,
				},
			}

			info, err := client.CheckInstance(t.Context(), "test.example")
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("CheckInstance error = %v, want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("CheckInstance unexpected error: %v", err)
			}

			if info.Version != tt.wantVersion {
				t.Fatalf("Version = %q, want %q", info.Version, tt.wantVersion)
			}
		})
	}
}

type rewriteHostTransport struct {
	targetHost string
	base       http.RoundTripper
}

func (rt rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Host = rt.targetHost
	return rt.base.RoundTrip(clone)
}
