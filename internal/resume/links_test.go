package resume

import "testing"

// hrefOf is the link contactLinks puts behind a contact value, "" when it is plain text.
func hrefOf(t *testing.T, d *ResumeData, text string) (string, bool) {
	t.Helper()
	for _, c := range contactLinks(d) {
		if c.text == text {
			return c.href, true
		}
	}
	return "", false
}

func TestPhoneLinks(t *testing.T) {
	for in, want := range map[string]string{
		"+31 (0)6 1234 5678":   "tel:+31612345678", // the trunk 0 in brackets is not dialled from abroad
		"+31(0)6-12345678":     "tel:+31612345678",
		"+44 (0) 20 7946 0000": "tel:+442079460000",
		"+31 6 1234 5678":      "tel:+31612345678",
		"06 1234 5678":         "tel:0612345678", // no country code: the 0 is the number
		"(0)6 1234 5678":       "tel:0612345678",
		"+1 (555) 010.9999":    "tel:+15550109999",
	} {
		got, ok := hrefOf(t, &ResumeData{Phone: in}, in)
		if !ok || got != want {
			t.Errorf("phone %q: href %q, want %q", in, got, want)
		}
	}
}
