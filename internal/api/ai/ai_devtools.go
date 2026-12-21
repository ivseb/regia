//go:build devtools

package ai

import (
	"regia/internal/devtools/fakeai"
)

// Il fornitore AI finto esiste solo nei binari di sviluppo e di prova (tag devtools).
func init() { devAIKind = fakeai.Register }
