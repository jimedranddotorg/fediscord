package browser

import (
	"testing"
)

func TestValidateURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "valid https url",
			input: "https://discord.com/oauth2/authorize?client_id=123",
			want:  "https://discord.com/oauth2/authorize?client_id=123",
		},
		{
			name:  "trims surrounding whitespace",
			input: "  https://mastodon.social/oauth/authorize  ",
			want:  "https://mastodon.social/oauth/authorize",
		},
		{
			name:    "rejects empty url",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "rejects http scheme",
			input:   "http://example.com/auth",
			wantErr: true,
		},
		{
			name:    "rejects file scheme",
			input:   "file:///etc/passwd",
			wantErr: true,
		},
		{
			name:    "rejects javascript scheme",
			input:   "javascript:alert(1)",
			wantErr: true,
		},
		{
			name:    "rejects missing host",
			input:   "https:///path",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ValidateURL(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ValidateURL(%q) expected error, got %q", tt.input, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("ValidateURL(%q) unexpected error: %v", tt.input, err)
			}

			if got != tt.want {
				t.Fatalf("ValidateURL(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
