package cli

import "testing"

func TestRedactURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://user:ghp_secret@github.com/acme/profile.git", "https://user:***@github.com/acme/profile.git"},
		{"https://ghp_secret@github.com/acme/profile.git", "https://***@github.com/acme/profile.git"},
		{"https://a:b@c@host/x?y=@z", "https://a:***@host/x?y=@z"},
		{"https://github.com/acme/profile.git", "https://github.com/acme/profile.git"},
		{"git@github.com:acme/profile.git", "git@github.com:acme/profile.git"},
		{"/srv/git/profile.git", "/srv/git/profile.git"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := redactURL(tt.in); got != tt.want {
			t.Errorf("redactURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
