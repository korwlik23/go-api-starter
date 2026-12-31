package domain

// Outcome is what an import will do, or did, with one entry.
type Outcome string

const (
	OutcomeCreate    Outcome = "create"
	OutcomeUnchanged Outcome = "unchanged"
	// OutcomeConflict is an entry that exists with other values. It is skipped
	// unless the person chose to overwrite.
	OutcomeConflict    Outcome = "conflict"
	OutcomeOverwritten Outcome = "overwritten"
	// OutcomeBlocked is an entry that cannot be imported. Its note says why.
	OutcomeBlocked Outcome = "blocked"
)

// Notes are codes; screens translate them.
const (
	NoteInvalid          = "invalid"
	NoteUnknownSection   = "unknown_section"
	NoteLocaleMissing    = "locale_missing"
	NoteAddressTaken     = "address_taken"
	NoteKindDiffers      = "kind_differs"
	NoteFileNeeded       = "file_needed"
	NoteGoesOffline      = "goes_offline"
	NoteImagesMissing    = "images_missing"
	NoteChangedMeanwhile = "changed_meanwhile"
	NoteDenied           = "denied"
	NoteFailed           = "failed"
)

type ReportItem struct {
	Section string  `json:"section"`
	Key     string  `json:"key"`
	Outcome Outcome `json:"outcome"`
	Note    string  `json:"note,omitempty"`
}

type Report []ReportItem
