package supplier

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/sqlval"
)

// SAL e deliverable in attesa: l'elenco di ciò che il fornitore ha
// dichiarato o consegnato e che aspetta l'accettazione, con il collegamento diretto e la decisione in
// un passo. Lo leggono la Panoramica del progetto e «Da fare». In «Da fare» le voci vanno ai PM del
// progetto e, se il progetto non ne ha, al PMO: gli stessi destinatari della notifica (notifyPM).

// Waiting è un SAL dichiarato o un deliverable consegnato, da accettare o respingere.
type Waiting struct {
	Kind        string    `json:"kind"` // claim | deliverable
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Title       string    `json:"title"`  // del deliverable; per il SAL il numero
	Number      int       `json:"number"` // del SAL
	Percent     *float64  `json:"percent"`
	AmountCents *int64    `json:"amount_cents"`
	Project     core.Ref  `json:"project"`
	WorkPackage core.Ref  `json:"work_package"`
	By          *string   `json:"by"`
	Since       time.Time `json:"since"`
	Note        string    `json:"note"`
	CanDecide   bool      `json:"can_decide"`
}

// WaitingItems trasforma le righe in attesa di accettazione nell'elenco della risposta; i flag nascondono importi e azioni a chi non li vede.
func WaitingItems(rows []projectsql.WaitingRow, amounts, decide bool) []Waiting {
	out := make([]Waiting, 0, len(rows))
	for _, r := range rows {
		x := Waiting{Kind: r.Kind, ID: r.EID, Key: sqlval.Deref(r.Ref), Title: r.Title, Number: int(r.Number),
			Project:     core.Ref{ID: r.ProjectID, Key: sqlval.Deref(r.ProjectRef), Title: r.ProjectTitle},
			WorkPackage: core.Ref{ID: r.WpID, Key: sqlval.Deref(r.WpRef), Title: r.WpTitle},
			By:          r.DisplayName, Since: r.Since, Note: r.Note, CanDecide: decide}
		if r.HasPct {
			x.Percent = &r.Pct
		}
		if amounts {
			x.AmountCents = r.Amt
		}
		out = append(out, x)
	}
	return out
}

// WaitingOf: SAL e deliverable in attesa del progetto, per la Panoramica. Gli importi li vede chi
// pianifica; decide il PM o il PMO (canDecide).
func (s *Service) WaitingOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Waiting, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	plan, err := core.CanPlan(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	decide, err := core.CanDecide(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	rows, err := projectsql.New(tx).Waiting(ctx, projectsql.WaitingParams{ProjectID: &el.ID, PageSize: 200})
	if err != nil {
		return nil, err
	}
	return WaitingItems(rows, plan || decide, decide), nil
}

// WaitingFor: SAL e deliverable in attesa nei progetti di cui il membro è PM (o PMO, senza PM).
func WaitingFor(ctx context.Context, tx pgx.Tx, memberID string, limit int) ([]Waiting, error) {
	if memberID == "" {
		return []Waiting{}, nil
	}
	// Un progetto annullato o chiuso non aspetta più niente (resolved_at si riempie con «Fatto» e «Annullato»).
	rows, err := projectsql.New(tx).Waiting(ctx, projectsql.WaitingParams{MemberID: &memberID, PageSize: int64(limit)})
	if err != nil {
		return nil, err
	}
	return WaitingItems(rows, true, true), nil
}
