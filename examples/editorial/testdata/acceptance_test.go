package editorial_test

import (
	"testing"

	"example.test/editorial"
)

func TestEditorialAcceptance(t *testing.T) {
	for _, tc := range []struct {
		name, slug, license, credit string
		sponsored, approved         bool
		want                        string
	}{
		{"minimum", "7", "staff", "Jo", false, false, "live/7 by Jo"},
		{"maximum", " 123456789012345678901234 ", "licensed", "R", false, true, "live/123456789012345678901234 by R"},
		{"trim-and-preserve", "\u2003w9-2-a\t", "\nlicensed ", "\u00a0Zoë  D'Arcy\n", false, false, "live/w9-2-a by Zoë  D'Arcy"},
		{"approved", " city-news ", " staff ", " P.  Singh\t", true, true, "live/city-news by P.  Singh"},
		{"declined", " wire-3 ", "licensed", "AP", true, false, "declined/wire-3"},
		{"staff-declined", "w", "staff", "Desk", true, false, "declined/w"},
		{"licensed-approved", "9-0", "licensed", " AP ", true, true, "live/9-0 by AP"},
		{"no-license", "story", "", "Desk", false, true, "hold/story"},
		{"staff-case", "morning", "Staff", "Staff", true, true, "hold/morning"},
		{"licensed-case", "late", "LICENSED", "AP", false, false, "hold/late"},
		{"unknown", " night ", "guest", "AP", true, false, "hold/night"},
		{"staff-no-credit", "a", "staff", " \n\u2003", true, true, "hold/a"},
		{"licensed-no-credit", "b", "licensed", "", false, false, "hold/b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := editorial.Process(t.Context(), tc.slug, tc.license, tc.credit, tc.sponsored, tc.approved)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q, nil", got, err, tc.want)
			}
		})
	}
	for _, slug := range []string{"", "  \t", "-a", "a- ", "a--b", "-", "A", "a_b", "a b", "x/y", "ñ", "١", "a\nb", "1234567890123456789012345"} {
		t.Run("invalid/"+slug, func(t *testing.T) {
			got, err := editorial.Process(t.Context(), slug, "staff", "Desk", true, true)
			if err == nil || got != "" {
				t.Fatalf("slug %q returned %q, %v; want empty output and an error", slug, got, err)
			}
		})
	}
	t.Run("validation-before-hold", func(t *testing.T) {
		got, err := editorial.Process(t.Context(), "a---b", "", "", false, false)
		if err == nil || got != "" {
			t.Fatalf("invalid and ineligible returned %q, %v", got, err)
		}
	})
}
