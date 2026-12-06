package main

import "testing"

func TestEscapeWhitespace(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"/tmp/simple", "/tmp/simple"},
		{"/Users/me/Library/Application Support/Google Chrome", `/Users/me/Library/Application\ Support/Google\ Chrome`},
		{"/tmp/a\tb", "/tmp/a\\\tb"},
	}

	for _, tc := range tests {
		if got := escapeWhitespace(tc.in); got != tc.want {
			t.Fatalf("escapeWhitespace(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
