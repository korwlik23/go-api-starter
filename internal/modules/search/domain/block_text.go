package domain

import (
	"encoding/json"
	"strings"
)

// textKeys are the block fields a page shows to its reader, in reading order.
// Anything else, such as an asset id or a URL, must not become searchable.
var textKeys = []string{
	"heading", "title", "question", "label", "text", "body", "answer", "description",
	"alt", "caption", "values", "columns", "rows", "steps", "items",
}

// blockText returns nothing for blocks it cannot read: the title still makes the
// content findable.
func blockText(raw []byte) string {
	var blocks []struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, block := range blocks {
		parts = appendText(parts, block.Data)
	}
	return strings.Join(parts, " ")
}

func appendText(parts []string, value any) []string {
	switch typed := value.(type) {
	case string:
		return append(parts, typed)
	case []any:
		for _, item := range typed {
			parts = appendText(parts, item)
		}
	case map[string]any:
		for _, key := range textKeys {
			parts = appendText(parts, typed[key])
		}
	}
	return parts
}
