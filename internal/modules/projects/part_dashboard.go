package projects

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/platform/sqlval"
)

// Il cruscotto della parte: ciò che serve a chi la segue per gestirla, oltre a piano e conti di part.go.
// I conti nel tempo (consumato e impegnato per mese), le persone che ci hanno lavorato (ore registrate) e i
// rischi collegati alla parte. E «le mie parti»: le parti che l'attore segue, su tutti i progetti aperti.

// PartMonth: consumato e impegnato della parte in un mese (primo giorno del mese).
type PartMonth struct {
	Period         string `json:"period"`
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

// PartPerson: le ore registrate da una persona sul lavoro della parte.
type PartPerson struct {
	Name    string `json:"name"`
	Minutes int64  `json:"minutes"`
}

// PartBoard è il cruscotto della parte.
type PartBoard struct {
	Months []PartMonth  `json:"months"`
	People []PartPerson `json:"people"`
	Risks  []ItemRef    `json:"risks"`
	// CanSeeMoney: chi guarda vede importi e ore (segue la parte, pianifica il progetto o legge la finanza).
	CanSeeMoney bool `json:"can_see_money"`
	// CanLinkRisk: chi guarda collega e toglie i rischi della parte.
	CanLinkRisk bool `json:"can_link_risk"`
}

// GetPartBoard restituisce il cruscotto del work package indicato.
func (s *Service) GetPartBoard(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (*PartBoard, error) {
	el, projectID, err := s.item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	out := &PartBoard{Months: []PartMonth{}, People: []PartPerson{}, Risks: []ItemRef{}}
	plans, err := canPlanPart(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, err
	}
	out.CanSeeMoney = plans || finance.CanRead(actor)
	out.CanLinkRisk = plans || actor.Has("risk.admin")
	if out.CanSeeMoney {
		months, err := suppliersql.New(tx).PartMonths(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		for _, r := range months {
			out.Months = append(out.Months, PartMonth{Period: r.Period, ActualCents: r.ActualCents, CommittedCents: r.CommittedCents})
		}
		people, err := suppliersql.New(tx).PartPeople(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		for _, r := range people {
			out.People = append(out.People, PartPerson{Name: r.DisplayName, Minutes: r.Minutes})
		}
	}
	if out.Risks, err = s.linkedRisks(ctx, tx, actor, []string{el.ID}); err != nil {
		return nil, err
	}
	return out, nil
}

// linkedRisks: i rischi aperti collegati agli elementi indicati (il primo è quello «di casa»: OwnLink vale lì).
func (s *Service) linkedRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]ItemRef, error) {
	rows, err := suppliersql.New(tx).LinkedRisks(ctx, suppliersql.LinkedRisksParams{Ids: ids, Actor: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	risks := make([]ItemRef, 0, len(rows))
	for _, r := range rows {
		risks = append(risks, ItemRef{Kind: "risk", ID: r.KID, Key: r.Ref, Title: r.Title, State: r.Name, Via: r.Via, OwnLink: r.OwnLink})
	}
	// I rischi si vedono in breve (chiave, titolo, stato) anche senza leggere il registro.
	if risks, err = limitRefs(ctx, tx, s.reader(actor.Brief()), risks); err != nil {
		return nil, err
	}
	full := s.reader(actor)
	for i := range risks {
		ok, err := full.can(ctx, tx, risks[i].ID)
		if err != nil {
			return nil, err
		}
		risks[i].NoAccess = !ok
	}
	if risks == nil {
		risks = []ItemRef{}
	}
	return risks, nil
}

// MyPart: una parte che l'attore segue, con ciò che gli serve per decidere dove guardare.
type MyPart struct {
	Part
	Project      Ref     `json:"project"`
	ProjectState string  `json:"project_state"`
	Progress     float64 `json:"progress"`
	Start        *string `json:"start"`
	End          *string `json:"end"`
	VarianceDays *int    `json:"variance_days"`
	// NextMilestone: la prossima milestone della parte non ancora raggiunta.
	NextMilestone *ItemRef `json:"next_milestone"`
	// OpenRisks: i rischi aperti collegati alla parte.
	OpenRisks int `json:"open_risks"`
}

// MyParts: le parti che l'attore segue.
type MyParts struct {
	Currency string   `json:"currency"`
	Parts    []MyPart `json:"parts"`
}

// myPartOf prepara la riga della parte di un progetto: false se il progetto non è leggibile o la parte non è una sola
// per chi guarda; i piani già letti si riusano tramite plans.
func (s *Service) myPartOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, h suppliersql.MyPartsRow, plans map[string]*Plan) (MyPart, bool, error) {
	proj, err := s.eng.Get(ctx, tx, actor, h.WProjectID)
	if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
		return MyPart{}, false, nil
	}
	if err != nil {
		return MyPart{}, false, err
	}
	ps, err := s.parts(ctx, tx, actor, proj, h.WElementID)
	if err != nil {
		return MyPart{}, false, err
	}
	if len(ps.Parts) != 1 {
		return MyPart{}, false, nil
	}
	mp := MyPart{Part: ps.Parts[0], Project: ps.Project, ProjectState: h.Name}
	plan, ok := plans[h.WProjectID]
	if !ok {
		if _, plan, err = s.Numbers(ctx, tx, actor, proj.Key); err != nil {
			if !errors.Is(err, engine.ErrNotFound) && !errors.Is(err, engine.ErrForbidden) {
				return MyPart{}, false, err
			}
			plan = nil
		}
		plans[h.WProjectID] = plan
	}
	fillFromPlan(&mp, plan, h.WElementID)
	risks, err := s.linkedRisks(ctx, tx, actor, []string{h.WElementID})
	if err != nil {
		return MyPart{}, false, err
	}
	mp.OpenRisks = len(risks)
	return mp, true, nil
}

// fillFromPlan riporta sulla parte avanzamento, date e prossima milestone aperta dal piano del progetto (se c'è).
func fillFromPlan(mp *MyPart, plan *Plan, partID string) {
	if plan != nil {
		for i := range plan.Items {
			it := &plan.Items[i]
			switch {
			case it.ID == partID:
				mp.Progress, mp.Start, mp.End, mp.VarianceDays = it.Progress, it.Start, it.End, it.VarianceDays
			case it.Kind == TypeMilestone && it.ParentID != nil && *it.ParentID == partID && it.StateCategory != "done" && it.StateCategory != "cancelled":
				if d := it.End; d != nil && (mp.NextMilestone == nil || mp.NextMilestone.Date == nil || *d < *mp.NextMilestone.Date) {
					r := ItemRef{ID: it.ID, Key: it.Key, Title: it.Title, Kind: it.Kind, Date: d, State: it.State}
					mp.NextMilestone = &r
				}
			}
		}
	}
}

// GetMyParts elenca le parti dei progetti aperti in cui l'attore ha un ruolo che pianifica la parte.
func (s *Service) GetMyParts(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*MyParts, error) {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &MyParts{Currency: st.BaseCurrency, Parts: []MyPart{}}
	if ok, err := installed(ctx, tx); err != nil || !ok || actor.MemberID == "" {
		return out, err
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil || len(roles) == 0 {
		return out, err
	}
	hits, err := suppliersql.New(tx).MyParts(ctx, suppliersql.MyPartsParams{MemberID: actor.MemberID, Roles: roles})
	if err != nil {
		return nil, err
	}
	plans := map[string]*Plan{}
	for _, h := range hits {
		mp, keep, err := s.myPartOf(ctx, tx, actor, h, plans)
		if err != nil {
			return nil, err
		}
		if !keep {
			continue
		}
		out.Parts = append(out.Parts, mp)
	}
	return out, nil
}

// followsAPart: l'attore segue almeno una parte aperta del progetto (un ruolo che pianifica la parte).
func followsAPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil || len(roles) == 0 {
		return false, err
	}
	return suppliersql.New(tx).FollowsPart(ctx, suppliersql.FollowsPartParams{ProjectID: projectID, MemberID: actor.MemberID, Roles: roles})
}
