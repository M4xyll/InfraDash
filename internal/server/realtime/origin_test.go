package realtime

import (
	"path"
	"testing"
)

func TestOriginPatternsMatchLiterally(t *testing.T) {
	origins := []string{"https://dash.example.com", "http://[::1]:8080", "http://localhost:5173"}
	for i, p := range originPatterns(origins) {
		if ok, err := path.Match(p, origins[i]); err != nil || !ok {
			t.Errorf("pattern %q does not match %q: %v", p, origins[i], err)
		}
	}
	p := originPatterns([]string{"https://a?b*c"})[0]
	if ok, _ := path.Match(p, "https://aXbYYc"); ok {
		t.Fatal("glob metacharacters must be escaped")
	}
}
