package main

import "testing"

func TestEscapePath(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"/tmp/simple", "/tmp/simple"},
		{"/Users/me/Library/Application Support/Google Chrome", `/Users/me/Library/Application\ Support/Google\ Chrome`},
		{"/Users/me/Downloads/App (1).dmg", `/Users/me/Downloads/App\ \(1\).dmg`},
		{"/tmp/a[0] {b} $c & 'd' \"e\" #1;f", `/tmp/a\[0\]\ \{b\}\ \$c\ \&\ \'d\'\ \"e\"\ \#1\;f`},
		{"/tmp/a\tb", "/tmp/a\\\tb"},
		{"/Users/me/Downloads/文件 (2).pkg", `/Users/me/Downloads/文件\ \(2\).pkg`},
	}

	for _, tc := range tests {
		if got := escapePath(tc.in); got != tc.want {
			t.Fatalf("escapePath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
