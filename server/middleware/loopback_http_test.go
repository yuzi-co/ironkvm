package middleware

import "testing"

func TestRedirectHost(t *testing.T) {
	cases := []struct {
		host, port, want string
	}{
		{"nanokvm.local", "443", "nanokvm.local"},
		{"nanokvm.local:80", "443", "nanokvm.local"},
		{"10.0.0.2", "8443", "10.0.0.2:8443"},
		{"[fe80::1]:80", "443", "[fe80::1]"},
		{"[fe80::1]", "8443", "[fe80::1]:8443"},
		{"kvm_1.lan", "443", "kvm_1.lan"},
	}
	for _, c := range cases {
		got, ok := redirectHost(c.host, c.port)
		if !ok || got != c.want {
			t.Errorf("redirectHost(%q, %q) = %q, %v; want %q", c.host, c.port, got, ok, c.want)
		}
	}
}

func TestRedirectHostRejectsOpenRedirect(t *testing.T) {
	for _, host := range []string{
		"evil.example/", "evil.example/x", "user@evil.example", "a@b",
		"evil.example\\x", "evil.example?x", "evil.example#x", "", "a b",
	} {
		if got, ok := redirectHost(host, "443"); ok {
			t.Errorf("redirectHost(%q) = %q, want rejected", host, got)
		}
	}
}
