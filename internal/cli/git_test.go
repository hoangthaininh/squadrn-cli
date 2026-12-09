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

func TestSameURL(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"git@github.com:acme/profile.git", "git@github.com:acme/profile", true},
		{"https://github.com/acme/profile/", "https://github.com/acme/profile.git", true},
		{"file:///srv/profile.git/", "file:///srv/profile.git", true},
		{"git@github.com:acme/profile.git", "git@github.com:globex/profile.git", false},
		{"https://github.com/acme/profile.git", "git@github.com:acme/profile.git", false},
	}
	for _, tt := range tests {
		if got := sameURL(tt.a, tt.b); got != tt.want {
			t.Errorf("sameURL(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

// A git error names the subcommand, not the -c option before it.
func TestSubcommand(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"commit", "-m", "x"}, "commit"},
		{[]string{"-c", "user.name=squadrn", "-c", "user.email=squadrn@localhost", "commit"}, "commit"},
		{nil, ""},
	} {
		if got := subcommand(tt.args); got != tt.want {
			t.Errorf("subcommand(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}
}
