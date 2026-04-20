package discovery

import "testing"

func TestParseGitHubRepo(t *testing.T) {
	cases := map[string]string{
		"git@github.com:steipete/discrawl.git":     "steipete/discrawl",
		"ssh://git@github.com/steipete/discrawl":   "steipete/discrawl",
		"https://github.com/steipete/discrawl.git": "steipete/discrawl",
		"github.com/steipete/discrawl":             "steipete/discrawl",
	}
	for input, expected := range cases {
		got, err := ParseGitHubRepo(input)
		if err != nil {
			t.Fatalf("ParseGitHubRepo(%q) returned error: %v", input, err)
		}
		if got != expected {
			t.Fatalf("ParseGitHubRepo(%q) = %q, want %q", input, got, expected)
		}
	}
}
