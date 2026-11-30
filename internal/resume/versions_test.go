package resume

import "testing"

func TestPlainDate(t *testing.T) {
	for in, want := range map[string]string{
		"2026-11-20 11:49:54": "20 Nov 2026", "2026-03-05 00:00:00": "5 Mar 2026", "": "", "junk": "junk",
	} {
		if got := plainDate(in); got != want {
			t.Errorf("plainDate(%q) = %q, want %q", in, got, want)
		}
	}
}
