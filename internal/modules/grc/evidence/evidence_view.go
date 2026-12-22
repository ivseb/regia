package evidence

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Viste

// EvidenceView è il dettaglio di un'evidenza.
type EvidenceView struct {
	coverage.EvidenceRef
	Note string               `json:"note"`
	URL  string               `json:"url"`
	Page *catalog.ElementLink `json:"page"`
	// PageRestricted: l'evidenza è una pagina che chi guarda non può leggere; c'è, ma non si dice quale.
	PageRestricted bool            `json:"page_restricted,omitempty"`
	Source         string          `json:"source"`
	Collector      string          `json:"collector"`
	ExternalRef    string          `json:"external_ref"`
	ValidFrom      time.Time       `json:"valid_from"`
	ValidatedAt    *time.Time      `json:"validated_at"`
	Signature      string          `json:"signature"`
	SignatureOK    bool            `json:"signature_ok"`
	StatusNote     string          `json:"status_note"`
	CreatedBy      string          `json:"created_by"`
	Linked         []LinkedControl `json:"linked_controls"`
	Attachments    int             `json:"attachments"`
	Can            EvidenceCan     `json:"can"`
}

// LinkedControl è un controllo a cui l'evidenza è collegata, con il grado dichiarato.
type LinkedControl struct {
	catalog.ElementLink
	Coverage string `json:"coverage,omitempty"`
	Via      string `json:"via"`
}

// EvidenceCan sono le azioni permesse sull'evidenza.
type EvidenceCan struct {
	Validate bool `json:"validate"`
	Reject   bool `json:"reject"`
	Revoke   bool `json:"revoke"`
	// Edit: si può correggere (manuale, in bozza o scaduta; solo chi la creerebbe).
	Edit bool `json:"edit"`
}

// Evidence restituisce un'evidenza: la vede chi ha grc.read o è responsabile di un suo controllo.
func (s *Service) Evidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*EvidenceView, error) {
	id, err := s.evidenceID(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	sig, r, err := loadSig(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	rows, err := q.EvidenceLinkedControls(ctx, grcsql.EvidenceLinkedControlsParams{EvidenceID: id, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	linked, owner, ownAll := linkedControlsOf(rows)
	if !core.CanRead(actor) && !owner {
		return nil, engine.ErrForbidden
	}
	m, sc, err := s.evidenceModel(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	names, err := q.MemberDisplayNames(ctx, grcsql.MemberDisplayNamesParams{ValidatedBy: &r.validatedBy, CreatedBy: &r.createdBy})
	if err != nil {
		return nil, err
	}
	validatedBy, createdBy := names.ValidatedBy, names.CreatedBy
	ev := &coverage.EvModel{ID: r.id, Key: r.key, Title: r.title, Kind: r.kind, Collector: r.collector, Status: r.status, Scope: sc.Id(),
		ValidFrom: r.validFrom, ValidUntil: r.validUntil, ValidatedBy: validatedBy, ValidatedAt: r.validatedAt, Signature: r.signature}
	v := &EvidenceView{EvidenceRef: m.EvRef(ev), Note: r.body, URL: r.url, Source: r.source, Collector: r.collector, ValidFrom: r.validFrom,
		ValidatedAt: r.validatedAt, Signature: r.signature, CreatedBy: createdBy, Linked: linked, Attachments: len(r.attachments),
		Can: s.evidenceCan(actor, r, owner && ownAll)}
	extra, err := q.EvidenceExtra(ctx, id)
	if err != nil {
		return nil, err
	}
	v.StatusNote, v.ExternalRef = extra.StatusNote, sqlval.Deref(extra.ExternalRef)
	if err := s.fillEvidencePage(ctx, tx, actor, q, r, v); err != nil {
		return nil, err
	}
	if r.validatedAt != nil && r.signature != "" {
		sig.validUntil, sig.at, sig.signer = r.validUntil, *r.validatedAt, r.signer()
		v.SignatureOK = sig.signature() == r.signature
	}
	return v, nil
}

// linkedControlsOf traduce i controlli collegati e dice se chi guarda è responsabile di almeno uno e di tutti.
func linkedControlsOf(rows []grcsql.EvidenceLinkedControlsRow) ([]LinkedControl, bool, bool) {
	linked := []LinkedControl{}
	owner, ownAll := false, true
	for _, l := range rows {
		linked = append(linked, LinkedControl{ElementLink: catalog.ElementLink{ID: l.ID, Key: sqlval.Deref(l.Ref), Title: l.Title}, Coverage: l.Coverage, Via: l.Via})
		if l.IsOwner != nil && *l.IsOwner {
			owner = true
		} else {
			ownAll = false
		}
	}
	return linked, owner, ownAll
}

// evidenceModel prepara il modello minimo (impostazioni e perimetro) che serve a descrivere una sola evidenza.
func (s *Service) evidenceModel(ctx context.Context, tx pgx.Tx, r *evRow) (*coverage.Model, coverage.Scope, error) {
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return nil, coverage.Scope{}, err
	}
	m := &coverage.Model{Now: s.Now(), Settings: st, Scopes: map[string]coverage.Scope{coverage.TenantScope.Id(): coverage.TenantScope}}
	m.Notice = m.Now.AddDate(0, 0, st.ExpiryNoticeDays)
	sc := coverage.TenantScope
	if r.target != "" {
		if sc, err = s.scopeByID(ctx, tx, r.scopeKind, r.target); err != nil {
			return nil, coverage.Scope{}, err
		}
	}
	m.Scopes[sc.Id()] = sc
	return m, sc, nil
}

// evidenceCan dice quali azioni l'attore può fare su un'evidenza; ownsAll vale se è responsabile di tutti i suoi controlli.
func (s *Service) evidenceCan(actor engine.Actor, r *evRow, ownsAll bool) EvidenceCan {
	return EvidenceCan{Validate: actor.Has(core.PermAdmin) && r.status == "draft" && (r.createdBy != actor.MemberID || engine.ActsAsAdmin(actor)),
		Reject: actor.Has(core.PermAdmin) && r.status == "draft", Revoke: actor.Has(core.PermAdmin) && r.status == "valid",
		Edit: r.source == "manual" && (actor.Has(core.PermAdmin) || ownsAll) &&
			(r.status == "draft" || (r.status == "valid" && r.validUntil != nil && !r.validUntil.After(s.Now())))}
}

// fillEvidencePage descrive la pagina dell'evidenza, o segna che c'è ma chi guarda non la può leggere.
func (s *Service) fillEvidencePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, r *evRow, v *EvidenceView) error {
	if r.page == "" {
		return nil
	}
	readable, err := s.Eng.CanRead(ctx, tx, actor, r.page)
	if err != nil {
		return err
	}
	v.PageRestricted = !readable
	if readable {
		if pg, err := q.ElementLinkByID(ctx, r.page); err == nil && pg.Ref != nil {
			v.Page = &catalog.ElementLink{ID: pg.ID, Key: *pg.Ref, Title: pg.Title}
		}
	}
	return nil
}

// EvidenceList elenca le evidenze (anche le verifiche dei requisiti di progetto), con filtro
// sullo stato: valid, expiring, expired, draft, rejected, revoked (vuoto = tutte).
func (s *Service) EvidenceList(ctx context.Context, tx pgx.Tx, actor engine.Actor, status string) ([]coverage.EvidenceRef, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	m, err := s.LoadModel(ctx, tx)
	if err != nil {
		return nil, err
	}
	byID := map[string]*coverage.EvidenceRef{}
	order := []string{}
	for _, c := range m.CtrlOrder {
		for _, ev := range c.Evidence {
			er := byID[ev.ID]
			if er == nil {
				ref := m.EvRef(ev)
				er = &ref
				byID[ev.ID] = er
				order = append(order, ev.ID)
			}
			if !coverage.ContainsStr(er.Controls, c.Key) {
				er.Controls = append(er.Controls, c.Key)
			}
		}
	}
	out := []coverage.EvidenceRef{}
	for _, id := range order {
		if er := byID[id]; status == "" || er.Status == status {
			out = append(out, *er)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ValidUntil, out[j].ValidUntil
		if a == nil || b == nil {
			return b == nil && a != nil
		}
		return a.Before(*b)
	})
	return out, nil
}
