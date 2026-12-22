package main

import "testing"

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		candidate string
		current   string
		want      bool
	}{
		{"v0.4.1", "0.5.0", false},
		{"v0.5.0", "0.5.0", false},
		{"0.5.0", "0.5.0", false},
		{"v0.5.1", "0.5.0", true},
		{"v0.10.0", "0.5.0", true},
		{"v1.0.0", "0.9.9", true},
		{"v0.4.9", "0.10.0", false},
		{"v0.5.0", "0.5.0-rc1", true},
		{"v0.5.0-rc1", "0.5.0", false},
		{"v0.5.0-rc2", "0.5.0-rc1", true},
		{"v0.5.1+build1", "0.5.0", true},
		{"invalid", "0.5.0", false},
		{"", "0.5.0", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.candidate, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}
