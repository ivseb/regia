package plan

import (
	"time"

	"regia/internal/platform/calendar"
)

// Parse legge una data del piano; restituisce nil se manca o non è valida.
func Parse(s *string) *time.Time {
	if s == nil {
		return nil
	}
	t, err := calendar.Parse(*s)
	if err != nil {
		return nil
	}
	return &t
}
