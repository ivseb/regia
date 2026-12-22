package remedy

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/audit"
)

// Campagne e ricette gestibili: cambiare titolo, scadenza e responsabile finché la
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
	if !vulns.CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	d, err := s.CampaignDetail(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if d.Status == "closed" {
		return nil, engine.InvalidCode("validation.devsecops.campaign_closed_edit", "id", "una campagna chiusa non si modifica: aprine una nuova")
	}
	changed := CampaignUpdateAudit{Number: d.Number}
	if in.Title != nil {
		if err := updateCampaignTitle(ctx, tx, d, *in.Title, &changed); err != nil {
			return nil, err
		}
	}
	if in.DueAt != nil {
		if err := s.updateCampaignDue(ctx, tx, d, *in.DueAt, &changed); err != nil {
			return nil, err
		}
	}
	if in.Owner != nil {
		if err := updateCampaignOwner(ctx, tx, d, *in.Owner, &changed); err != nil {
			return nil, err
		}
	}
	if changed.Changed() {
		if err := remedyAudit(ctx, tx, actor, "devsecops.campaign_update", "vuln_campaign", d.ID, changed); err != nil {
			return nil, err
		}
	}
	return s.CampaignDetail(ctx, tx, actor, d.ID)
}

func updateCampaignTitle(ctx context.Context, tx pgx.Tx, d *CampaignDetail, title string, changed *CampaignUpdateAudit) error {
	t := core.Clip(title, 200)
	if t == "" {
		return engine.Required("title", "il titolo non può essere vuoto")
	}
	if t != d.Title {
		if err := remedysql.New(tx).SetCampaignTitle(ctx, remedysql.SetCampaignTitleParams{ID: d.ID, Title: t}); err != nil {
			return err
		}
		changed.Title = true
	}
	return nil
}

func (s *Service) updateCampaignDue(ctx context.Context, tx pgx.Tx, d *CampaignDetail, dueAt time.Time, changed *CampaignUpdateAudit) error {
	due, now := dueAt.UTC(), s.NowUTC()
	if due.Before(now.Add(-time.Hour)) || due.After(now.AddDate(1, 0, 1)) {
		return engine.InvalidCode("validation.devsecops.campaign_due", "due_at", "la scadenza va da oggi a un anno")
	}
	if !due.Equal(d.DueAt) {
		if err := remedysql.New(tx).SetCampaignDue(ctx, remedysql.SetCampaignDueParams{ID: d.ID, DueAt: due}); err != nil {
			return err
		}
		changed.DueAt = &due
	}
	return nil
}

func updateCampaignOwner(ctx context.Context, tx pgx.Tx, d *CampaignDetail, ownerText string, changed *CampaignUpdateAudit) error {
	owner := strings.TrimSpace(ownerText)
	if owner == "" {
		return engine.Required("owner", "indica il responsabile")
	}
	id, err := remedysql.New(tx).MemberIDByText(ctx, owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidValue("owner", "responsabile non valido")
	}
	if err != nil {
		return err
	}
	if d.OwnerID == nil || *d.OwnerID != id {
		if err := remedysql.New(tx).SetCampaignOwner(ctx, remedysql.SetCampaignOwnerParams{ID: d.ID, OwnerID: &id}); err != nil {
			return err
		}
		changed.Owner = id
	}
	return nil
}

// DeleteRecipe toglie una ricetta. Le campagne che la usavano restano, senza ricetta (la
// chiave esterna le libera); se ne dà il numero nel risultato.
func (s *Service) DeleteRecipe(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (int, error) {
	if !vulns.CanSecure(actor) {
		return 0, engine.ErrForbidden
	}
	row, err := remedysql.New(tx).RecipeByRef(ctx, strings.TrimSpace(ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, engine.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	r := recipeFromRow(remedysql.RecipeByIDRow(row))
	if err := remedysql.New(tx).DeleteRecipe(ctx, r.ID); err != nil {
		return 0, err
	}
	err = remedyAudit(ctx, tx, actor, "devsecops.recipe_delete", "vuln_recipe", r.ID, RecipeDeleteAudit{Number: r.Number, Package: r.Package,
		Strategy: r.Strategy, Campaigns: r.Campaigns})
	return r.Campaigns, err
}

// Le chiavi dei dati nel registro sono lette dai cataloghi della storia: i tipi *Audit ne fissano nomi e forma.

// remedyAudit scrive nel registro i dati tipizzati di un'azione di bonifica.
func remedyAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// RecipeSaveAudit è il dettaglio scritto nel registro al salvataggio di una ricetta di bonifica:
// pacchetto, strategia e versione sicura.
type RecipeSaveAudit struct {
	Number      int    `json:"number"`
	Package     string `json:"package"`
	Strategy    string `json:"strategy"`
	SafeVersion string `json:"safe_version"`
	Parent      string `json:"parent"`
}

// RecipeDeleteAudit è il dettaglio scritto nel registro all'eliminazione di una ricetta, con il
// numero di campagne che la usavano.
type RecipeDeleteAudit struct {
	Number    int    `json:"number"`
	Package   string `json:"package"`
	Strategy  string `json:"strategy"`
	Campaigns int    `json:"campaigns"`
}

// CampaignOpenAudit è il dettaglio scritto nel registro all'apertura di una campagna: vulnerabilità,
// pacchetto, scadenza e numero di bersagli.
type CampaignOpenAudit struct {
	Number   int32     `json:"number"`
	Title    string    `json:"title"`
	CVE      string    `json:"cve"`
	Package  string    `json:"package"`
	DueAt    time.Time `json:"due_at"`
	Targets  int       `json:"targets"`
	Upstream bool      `json:"upstream"`
}

// CampaignCloseAudit è il dettaglio scritto nel registro alla chiusura di una campagna: se è
// completa, quanti bersagli sono risolti su quanti e la nota di chiusura.
type CampaignCloseAudit struct {
	Number   int    `json:"number"`
	Complete bool   `json:"complete"`
	Done     int    `json:"done"`
	Total    int    `json:"total"`
	Note     string `json:"note"`
}

// CampaignUpdateAudit è il dettaglio scritto nel registro alla modifica di una campagna: Number c'è
// sempre, gli altri campi solo se cambiati.
type CampaignUpdateAudit struct {
	Title  bool       `json:"title,omitempty"`
	DueAt  *time.Time `json:"due_at,omitempty"`
	Owner  string     `json:"owner,omitempty"`
	Number int        `json:"number"`
}

// Changed dice se la modifica ha cambiato almeno un campo; senza cambiamenti non si scrive nel registro.
func (c CampaignUpdateAudit) Changed() bool { return c.Title || c.DueAt != nil || c.Owner != "" }
