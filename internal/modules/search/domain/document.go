package domain

import (
	"strings"
	"time"
)

const (
	// IndexFormat changes whenever the indexed text is built differently. Content
	// indexed in an older format is indexed again.
	IndexFormat = 1

	maximumBodyRunes    = 20_000
	maximumSummaryRunes = 200
)

// Translation is the current state of content in one language.
type Translation struct {
	ID        string
	AccountID string
	ContentID string
	LocaleID  string
	Version   int64
	Title     string
	Excerpt   string
	Blocks    []byte
	Question  string
	Answer    string
}

// Stamp tells which state of a translation the index holds.
type Stamp struct {
	Version int64
	Format  int
}

func (translation Translation) Stamp() Stamp {
	return Stamp{Version: translation.Version, Format: IndexFormat}
}

// Document is the searchable form of a translation.
type Document struct {
	TranslationID string
	AccountID     string
	ContentID     string
	LocaleID      string
	Stamp         Stamp
	TitleText     string
	BodyText      string
	Summary       string
	Grams         []string
	IndexedAt     time.Time
}

func NewDocument(translation Translation, now time.Time) Document {
	body := strings.Join([]string{blockText(translation.Blocks), translation.Question, translation.Answer}, " ")
	summary := singleSpaced(translation.Excerpt)
	if summary == "" {
		summary = singleSpaced(body)
	}
	title := Normalize(translation.Title)
	bodyText := strings.TrimSpace(firstRunes(Normalize(translation.Excerpt+" "+body), maximumBodyRunes))
	return Document{
		TranslationID: translation.ID, AccountID: translation.AccountID,
		ContentID: translation.ContentID, LocaleID: translation.LocaleID, Stamp: translation.Stamp(),
		TitleText: title, BodyText: bodyText, Summary: shortened(summary), Grams: Grams(title + " " + bodyText), IndexedAt: now,
	}
}

func singleSpaced(text string) string { return strings.Join(strings.Fields(text), " ") }

func shortened(text string) string {
	if cut := firstRunes(text, maximumSummaryRunes); cut != text {
		return firstRunes(text, maximumSummaryRunes-1) + "…"
	}
	return text
}

func firstRunes(text string, limit int) string {
	count := 0
	for index := range text {
		if count == limit {
			return text[:index]
		}
		count++
	}
	return text
}
