package change

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/audit"
)

// TraceLink è la richiesta di collegare (o, con Remove, scollegare) un work package a un impatto della
// richiesta d'origine, per tracciare quale parte della richiesta realizza.
type TraceLink struct {
	Package string `json:"package"`
	Impact  string `json:"impact"`
	Remove  bool   `json:"remove"`
}

// TraceImpact è un impatto della richiesta d'origine con i work package del progetto che lo realizzano (solo
// quelli che chi legge può vedere); Included dice se almeno un work package lo copre.
type TraceImpact struct {
	ID       string   `json:"id"`
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Note     string   `json:"note"`
	Included bool     `json:"included"`
	Packages []string `json:"packages"`
}

// ProjectTrace è la tracciabilità tra progetto e impatti: elenco degli impatti, costo consuntivo (Actual) e
// stima (Estimate, nil se manca) nella valuta di base, e minuti lavorati (Minutes) sull'insieme dei work
// package.
type ProjectTrace struct {
	Actual   int64         `json:"actual"`
	Estimate *int64        `json:"estimate"`
	Currency string        `json:"currency"`
	Items    []TraceImpact `json:"items"`
	Minutes  int64         `json:"minutes"`
}

// I collegamenti supplementari non trasferiscono costi e non cambiano l'origine.
// Le ore si contano sull'unione delle famiglie di lavoro, prima di ogni collegamento.
func (s *Service) ImpactLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in *TraceLink) (*ProjectTrace, error) {
	p, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, p.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if in != nil {
		if err := s.changeImpactLink(ctx, tx, actor, p, in); err != nil {
			return nil, err
		}
	}
	rows, err := suppliersql.New(tx).Impacts(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	out := &ProjectTrace{Items: []TraceImpact{}}
	seen := map[string]bool{}
	readable := func(id string) (bool, error) {
		if ok, exists := seen[id]; exists {
			return ok, nil
		}
		ok, err := s.Eng.CanRead(ctx, tx, actor, id)
		seen[id] = ok
		return ok, err
	}
	for _, a := range rows {
		if ok, err := readable(a.XRequestID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if ok, err := readable(a.EID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		visible := []string{}
		for _, id := range a.Packages {
			if ok, err := readable(id); err != nil {
				return nil, err
			} else if ok {
				visible = append(visible, id)
			}
		}
		out.Items = append(out.Items, TraceImpact{ID: a.EID, Key: a.Ref, Title: a.Title, Note: a.TechnicalNote, Included: a.Exists, Packages: visible})
	}
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out.Currency = st.BaseCurrency
	totals, err := suppliersql.New(tx).ImpactTotals(ctx, p.ID)
	if err != nil {
		return out, err
	}
	out.Minutes, out.Actual, out.Estimate = *totals.Minutes, *totals.Actual, totals.Estimate
	return out, nil
}

func (s *Service) changeImpactLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *engine.Element, in *TraceLink) error {
	if !engine.IsUUID(in.Package) || !engine.IsUUID(in.Impact) {
		return engine.ErrNotFound
	}
	row, err := suppliersql.New(tx).LockImpact(ctx, suppliersql.LockImpactParams{ProjectID: p.ID, PackageID: in.Package, ImpactID: in.Impact})
	if err == pgx.ErrNoRows {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	for _, id := range []string{row.IRequestID, in.Package, in.Impact} {
		if ok, er := s.Eng.CanRead(ctx, tx, actor, id); er != nil {
			return er
		} else if !ok {
			return engine.ErrNotFound
		}
	}
	if row.Origin || (!row.Exists && !in.Remove) || p.StateCategory == "cancelled" || p.StateCategory == "done" {
		return engine.ErrConflict
	}
	var tag int64
	if in.Remove {
		tag, err = suppliersql.New(tx).RemoveImpact(ctx, suppliersql.RemoveImpactParams{PackageID: in.Package, ImpactID: in.Impact})
	} else {
		tag, err = suppliersql.New(tx).AddImpact(ctx, suppliersql.AddImpactParams{PackageID: in.Package, ImpactID: in.Impact, CreatedBy: actor.MemberID})
	}
	if err != nil {
		return err
	}
	if tag == 0 {
		return nil
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "project.impact_link", EntityType: "project", EntityID: p.ID,
		ActorMemberID: actor.MemberID, ActorAccountID: actor.AccountID, IP: actor.IP}, struct {
		Impact  string `json:"impact"`
		Package string `json:"package"`
		Removed bool   `json:"removed"`
	}{in.Impact, in.Package, in.Remove})
}
