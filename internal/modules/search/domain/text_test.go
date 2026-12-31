package domain

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeKeepsLettersMarksAndDigitsOnly(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]string{
		"  Hello,   WORLD! ": "hello world",
		"รับสร้างบ้าน (เชียงใหม่)": "รับสร้างบ้าน เชียงใหม่",
		"บ้าน\u200bเดี่ยว":         "บ้านเดี่ยว",
		"ＡＢＣ １２":                   "abc 12",
		"100% _off_ e-mail":        "100 off e mail",
		"a\x00b\nc":                "a b c",
		"!!!":                      "",
	} {
		require.Equal(t, want, Normalize(input), "%q", input)
	}
	require.Equal(t, Normalize("น้ำ"), Normalize("น้\u0e4d\u0e32"), "both ways of typing sara am")
}

func TestGramsOverlapInsideWordsAndAreUnique(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"บ้", "้า", "าน"}, Grams("บ้าน"))
	require.Equal(t, []string{"ab", "ba"}, Grams("abab x ab"))
	require.Empty(t, Grams("a b"))
}

func TestQueriesAreSplitIntoTermsAndBounded(t *testing.T) {
	t.Parallel()

	query, err := ParseQuery("  บ้าน  Loft บ้าน x ")
	require.NoError(t, err)
	require.Equal(t, []string{"บ้าน", "loft", "x"}, query.Terms)
	require.Equal(t, "บ้าน loft บ้าน x", query.Phrase)
	require.Subset(t, query.Grams, []string{"บ้", "lo"})

	for _, raw := range []string{"", "  ", "a", "ก ข", "%%", strings.Repeat("ก", 101), "a b c d e f g h ij", "\xff\xfeab"} {
		_, err := ParseQuery(raw)
		require.ErrorIs(t, err, ErrInvalidQuery, "%q", raw)
	}
	long, err := ParseQuery("abcdefghijklmnopqrstuvwxyz0123456789")
	require.NoError(t, err)
	require.Len(t, long.Grams, maximumQueryGrams)
}
