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
		"tel:+31 6 1234 5678":  "tel:+31612345678", // a typed prefix is not part of the number
		"TEL: +31 6 1234 5678": "tel:+31612345678",
		"(+31) 6 1234 5678":    "tel:+31612345678", // the plus inside a bracket still counts
		"(+31) (0)6 1234 5678": "tel:+31612345678",
		// one link takes one number: an extension or a second number is left out of it
		"+31 6 1234 5678 ext 9":            "tel:+31612345678",
		"+31 6 1234 5678 ext. 9":           "tel:+31612345678",
		"+31 6 1234 5678 x9":               "tel:+31612345678",
		"+31 6 1234 5678 / +31 20 1234567": "tel:+31612345678",
		"06 1234 5678, 020 1234567":        "tel:0612345678",
		"06 1234 5678; 020 1234567":        "tel:0612345678",
		"06 1234 5678 or 020 1234567":      "tel:0612345678",
	} {
		got, ok := hrefOf(t, &ResumeData{Phone: in}, in)
		if !ok || got != want {
			t.Errorf("phone %q: href %q, want %q", in, got, want)
		}
	}
}

func TestWebsiteLinks(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"example.com", "https://example.com"},
		{"www.example.com/me", "https://www.example.com/me"},
		{"https://example.com/me/", "https://example.com/me/"},
		{"http://example.com", "http://example.com"},
		{"httpbin.org", "https://httpbin.org"}, // starts with "http" but is no scheme
		{"httpbin.org/get", "https://httpbin.org/get"},
		{"HTTP://EXAMPLE.COM", "http://EXAMPLE.COM"}, // one scheme, not two
		{"HTTPS://Example.com/A", "https://Example.com/A"},
		{"example", ""},  // no dot in the host: not an address
		{"HTTP://X", ""}, // same, with a scheme
		{"http://localhost:8080", ""},
		{"my site.com", ""}, // not one address
		{"javascript:alert(1)", ""},
		{"https://.com", ""},
		{"münchen.de", "https://xn--mnchen-3ya.de"}, // a link is plain ASCII
		{"www.münchen.de/über", "https://www.xn--mnchen-3ya.de/%C3%BCber"},
		{"https://bücher.example/a", "https://xn--bcher-kva.example/a"},
		{"例え.jp", "https://xn--r8jz45g.jp"},
		{"Müller.de", "https://xn--mller-kva.de"}, // an IDN name has no capitals
		{"mün chen.de", ""},
		{"m\u00fcnchen..de", ""},
	} {
		for field, d := range map[string]*ResumeData{
			"website":  {Website: tc.in},
			"linkedin": {LinkedIn: tc.in},
		} {
			var got string
			var found bool
			for _, c := range contactLinks(d) {
				got, found = c.href, true
			}
			if !found {
				t.Errorf("%s %q: the value was not printed at all", field, tc.in)
				continue
			}
			if got != tc.want {
				t.Errorf("%s %q: href %q, want %q", field, tc.in, got, tc.want)
			}
		}
	}
}
