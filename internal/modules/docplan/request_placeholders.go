package docplan

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Segnaposto della richiesta d'origine nei modelli dei documenti: {{richiesta.titolo}},
// {{richiesta.chiave}}, {{richiesta.descrizione}}, {{richiesta.<campo>}} (chiave di un campo
// personalizzato) e {{richiesta.<fatto>}} (estimate_max, driver, approved_budget…). Si riferiscono
// alla prima richiesta d'origine del progetto, la più vecchia. Senza richiesta, o senza il dato,
// il segnaposto resta vuoto (come quelli del progetto senza valore).
func (s *Service) requestVars(ctx context.Context, tx pgx.Tx, projectID string, vars map[string]string) error {
	var reqID string
	err := tx.QueryRow(ctx, `select request_id::text from project_requests where project_id = $1 order by created_at, request_id limit 1`, projectID).Scan(&reqID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	req, err := s.eng.Get(ctx, tx, engine.SystemReader, reqID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	facts, err := s.eng.ElementFacts(ctx, tx, req)
	if err != nil {
		return err
	}
	for k, v := range facts {
		if !fieldKeyRe.MatchString(k) || len(v) == 0 {
			continue
		}
		parts := make([]string, 0, len(v))
		for _, x := range v {
			parts = append(parts, fmt.Sprint(x))
		}
		vars["richiesta."+k] = strings.Join(parts, ", ")
	}
	// Questi tre valgono sempre, anche se un campo o un fatto ha la stessa chiave.
	vars["richiesta.titolo"], vars["richiesta.chiave"], vars["richiesta.descrizione"] = req.Title, req.Key, req.BodyText
	return nil
}
