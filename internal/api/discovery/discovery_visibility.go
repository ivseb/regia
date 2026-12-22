package discovery

import (
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
)

// analysisVisibility dice se chi chiede vede le versioni in produzione e i rilasci.
func (e *discoveryEnv) analysisVisibility(tx pgx.Tx) (bool, bool, error) {
	focused, features, err := shared.CveFocus(e.ctx, tx, e.p)
	if err != nil {
		return false, false, err
	}
	return !focused || slices.Contains(features, "inventory"), !focused || slices.Contains(features, "releases"), nil
}
