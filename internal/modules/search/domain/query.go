package domain

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maximumQueryRunes = 100
	maximumQueryTerms = 8
	maximumQueryGrams = 16
)

var ErrInvalidQuery = errors.New("search: invalid query")

// Query is what a visitor typed. Content matches when it contains every term.
type Query struct {
	Phrase string
	Terms  []string
	// Grams narrow the candidates through the index. They can be fewer than the
	// terms have, because every term is checked against the text afterwards.
	Grams []string
}

func ParseQuery(raw string) (Query, error) {
	if !utf8.ValidString(raw) || utf8.RuneCountInString(raw) > maximumQueryRunes {
		return Query{}, ErrInvalidQuery
	}
	query := Query{Phrase: Normalize(raw)}
	for _, term := range strings.Fields(query.Phrase) {
		if !slices.Contains(query.Terms, term) {
			query.Terms = append(query.Terms, term)
		}
	}
	query.Grams = Grams(query.Phrase)
	// Without one term of two characters every document would be a candidate.
	if len(query.Terms) > maximumQueryTerms || len(query.Grams) == 0 {
		return Query{}, ErrInvalidQuery
	}
	if len(query.Grams) > maximumQueryGrams {
		query.Grams = query.Grams[:maximumQueryGrams]
	}
	return query, nil
}
