package gorm

import (
	"fmt"

	"github.com/korwlik23/go-api-starter/internal/modules/publishing/ports"
	"github.com/korwlik23/go-api-starter/internal/platform/database"
)

// contentWriteError names the one database refusal a user can solve: another
// content has the same key or address.
func contentWriteError(action string, err error) error {
	if database.IsDuplicateKey(err) {
		return ports.ErrContentAddressTaken
	}
	return fmt.Errorf("%s: %w", action, err)
}
