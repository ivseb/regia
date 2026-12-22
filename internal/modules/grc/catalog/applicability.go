package catalog

import (
	"time"
)

// RecomputeResult riassume un ricalcolo.
type RecomputeResult struct {
	Rows int       `json:"rows"`
	At   time.Time `json:"at"`
}
