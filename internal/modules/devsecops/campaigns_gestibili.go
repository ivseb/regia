package devsecops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Campagne e ricette gestibili (C13, C14): cambiare titolo, scadenza e responsabile finché la
// campagna è aperta; togliere una ricetta. Servono gli stessi permessi di chi le crea.
//
// La CVE e il pacchetto della campagna NON si cambiano: dai due si calcolano i bersagli, e gli
// eventi «entra nella campagna» scritti sui finding all'apertura resterebbero riferiti a un'altra
// campagna. Chi ha sbagliato soggetto chiude la campagna e ne apre una nuova.

// CampaignPatch: solo i campi presenti cambiano. Owner «» non è ammesso (il responsabile c'è sempre).
type CampaignPatch struct {
	Title *string    `json:"title"`
	DueAt *time.Time `json:"due_at"`
	Owner *string    `json:"owner"`
}

// UpdateCampaign modifica titolo, scadenza o responsabile di una campagna aperta.
func (s *Service) UpdateCampaign(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in CampaignPatch) (*CampaignDetail, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	d, err := s.CampaignDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if d.Status == "closed" {
		return nil, engine.InvalidCode("validation.devsecops.campaign_closed_edit", "id", "una campagna chiusa non si modifica: aprine una nuova")
	}
	changed := map[string]any{}
	if in.Title != nil {
		t := clip(*in.Title, 200)
		if t == "" {
			return nil, engine.Required("title", "il titolo non può essere vuoto")
		}
		if t != d.Title {
			if _, err := tx.Exec(ctx, `update vuln_campaigns set title = $2 where id = $1`, d.ID, t); err != nil {
				return nil, err
			}
			changed["title"] = true
		}
	}
	if in.DueAt != nil {
		due, now := in.DueAt.UTC(), s.now()
		if due.Before(now.Add(-time.Hour)) || due.After(now.AddDate(1, 0, 1)) {
			return nil, engine.InvalidCode("validation.devsecops.campaign_due", "due_at", "la scadenza va da oggi a un anno")
		}
		if !due.Equal(d.DueAt) {
			if _, err := tx.Exec(ctx, `update vuln_campaigns set due_at = $2 where id = $1`, d.ID, due); err != nil {
				return nil, err
			}
			changed["due_at"] = due
		}
	}
	if in.Owner != nil {
		owner := strings.TrimSpace(*in.Owner)
		if owner == "" {
			return nil, engine.Required("owner", "indica il responsabile")
		}
		var id string
		err := tx.QueryRow(ctx, `select id::text from members where id::text = $1`, owner).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("owner", "responsabile non valido")
		}
		if err != nil {
			return nil, err
		}
		if d.OwnerID == nil || *d.OwnerID != id {
			if _, err := tx.Exec(ctx, `update vuln_campaigns set owner_id = $2 where id = $1`, d.ID, id); err != nil {
				return nil, err
			}
			changed["owner"] = id
		}
	}
	if len(changed) > 0 {
		changed["number"] = d.Number
		if err := auditEvent(ctx, tx, actor, "devsecops.campaign_update", "vuln_campaign", d.ID, changed); err != nil {
			return nil, err
		}
	}
	return s.CampaignDetail(ctx, tx, actor, d.ID)
}

// DeleteRecipe toglie una ricetta. Le campagne che la usavano restano, senza ricetta (la
// chiave esterna le libera); se ne dà il numero nel risultato.
func (s *Service) DeleteRecipe(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (int, error) {
	if !canSecure(actor) {
		return 0, engine.ErrForbidden
	}
	r, err := scanRecipe(tx.QueryRow(ctx, "select "+recipeCols+" where r.id::text = $1 or ('RC-' || r.number) = upper($1)", strings.TrimSpace(ref)))
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, engine.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `delete from vuln_recipes where id = $1::uuid`, r.ID); err != nil {
		return 0, err
	}
	err = auditEvent(ctx, tx, actor, "devsecops.recipe_delete", "vuln_recipe", r.ID, map[string]any{"number": r.Number, "package": r.Package,
		"strategy": r.Strategy, "campaigns": r.Campaigns})
	return r.Campaigns, err
}
