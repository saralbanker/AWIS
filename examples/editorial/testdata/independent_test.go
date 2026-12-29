package editorial_test

import (
	"context"
	"strings"
	"testing"

	"example.test/editorial"
)

// Expectations come from the editorial brief before seeing the implementation.
func TestEditorialHeldOut(t *testing.T) {
	for _, c := range []struct {
		slug, license, credit string
		sponsored, approved   bool
		want                  string
	}{
		{"s0", "staff", "Q", false, false, "live/s0 by Q"},
		{"  demo-23 ", " licensed\t", "  StArt  M.\n", false, true, "live/demo-23 by StArt  M."},
		{"by-2", "staff", "  Téo ", true, false, "declined/by-2"},
		{"by-2", "licensed", "A\tB", true, true, "live/by-2 by A\tB"},
		{"by-2", "licensed", "A\tB", true, false, "declined/by-2"},
		{"12", "STAFF", "Y", true, true, "hold/12"},
		{"123456789012345678901234", "staff", "\t", true, false, "hold/123456789012345678901234"},
		{"a", "staff", "C", true, true, "live/a by C"},
		{"1", "licensed", "\u00a0", false, true, "hold/1"},
		{"1-2-3", "", "C", true, true, "hold/1-2-3"},
		{"case", "other", "C", false, false, "hold/case"},
		{"aa", "licensed", "", true, true, "hold/aa"},
		{"news", "staff", "O'Keefe & Björk", false, false, "live/news by O'Keefe & Björk"},
	} {
		got, err := editorial.Process(t.Context(), c.slug, c.license, c.credit, c.sponsored, c.approved)
		if err != nil || got != c.want {
			t.Errorf("input %+v returned %q, %v", c, got, err)
		}
	}
	for _, slug := range []string{"", "  ", "-slug", "ends-", "abc--def", "A", "a/b", "two words", "café", strings.Repeat("a", 25), "news_1", "x\ny", "-"} {
		if out, err := editorial.Process(t.Context(), slug, "public", "Q", true, true); err == nil || out != "" {
			t.Errorf("invalid slug %q returned %q %v", slug, out, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if out, err := editorial.Process(ctx, "abc", "staff", "Z", true, true); err == nil || out != "" {
		t.Errorf("cancelled client got %q %v", out, err)
	}
}
