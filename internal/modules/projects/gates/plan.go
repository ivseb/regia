package gates

import (
	"time"
)

// DateStr formatta un istante come data (UTC), o nil se manca.
func DateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.DateOnly)
	return &s
}
