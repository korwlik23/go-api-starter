// Package domain turns content into searchable text. Thai is written without
// spaces between words, so text is matched by short overlapping pieces instead
// of by words. That works the same for every language and database.
package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const gramRunes = 2

// Normalize makes text comparable: lower case, one width, and only letters,
// marks and digits with single spaces in between. The result has no character
// that is special in a LIKE pattern.
func Normalize(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	space := false
	for _, char := range norm.NFKC.String(strings.ToLower(norm.NFKC.String(text))) {
		switch {
		case unicode.Is(unicode.Cf, char):
			// Invisible characters such as the zero-width space inside Thai text.
			continue
		case char != unicode.ReplacementChar && (unicode.IsLetter(char) || unicode.IsMark(char) || unicode.IsNumber(char)):
			if space && builder.Len() > 0 {
				builder.WriteByte(' ')
			}
			space = false
			builder.WriteRune(char)
		default:
			space = true
		}
	}
	return builder.String()
}

// Grams lists the distinct two-character pieces of each word in normalized text.
func Grams(normalized string) []string {
	seen := map[string]struct{}{}
	grams := []string{}
	for _, word := range strings.Fields(normalized) {
		runes := []rune(word)
		for index := 0; index+gramRunes <= len(runes); index++ {
			gram := string(runes[index : index+gramRunes])
			if _, repeated := seen[gram]; repeated {
				continue
			}
			seen[gram] = struct{}{}
			grams = append(grams, gram)
		}
	}
	return grams
}
