package providers

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/sqlval"
)

// Fornitori ICT e registro delle informazioni (DORA, art. 28): anagrafica del fornitore,
// contratti con servizi, funzioni supportate, criticità, ubicazione dei dati, subappalti,
// strategia di uscita e date; applicazioni servite (relazione provided_by). Un fornitore è
// "critico" se serve un'applicazione che supporta una funzione critica o importante, oppure
// se un suo contratto lo dichiara: è un fatto calcolato, non un dato inserito.

var leiRe = regexp.MustCompile(`^[A-Z0-9]{18}[0-9]{2}$`)
var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)

// Substitutability sono i livelli di sostituibilità con il nome mostrato.
var Substitutability = map[string]string{"easy": "facile", "medium": "media", "hard": "difficile", "none": "impossibile"}

func normSubst(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range Substitutability {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

// CritNames sono i livelli di criticità con il nome mostrato.
var CritNames = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}

func normCriticality(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range CritNames {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

// ProviderInput crea o modifica un fornitore. Nella modifica solo i campi valorizzati cambiano.
type ProviderInput struct {
	Name             *string  `json:"name"`
	Description      *string  `json:"description"`
	LegalName        *string  `json:"legal_name"`
	LEI              *string  `json:"lei"`
	Country          *string  `json:"country"`
	ProviderType     *string  `json:"provider_type"`
	Intragroup       *bool    `json:"is_intragroup"`
	Substitutability *string  `json:"substitutability"`
	OwnerID          *string  `json:"owner_id"`
	Applications     []string `json:"applications"` // solo alla creazione
}

func (in *ProviderInput) validate() error {
	if in.LEI != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.LEI))
		if v != "" && !leiRe.MatchString(v) {
			return engine.InvalidValue("lei", "codice LEI non valido (20 caratteri: lettere maiuscole e cifre)")
		}
		in.LEI = &v
	}
	if in.Country != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.Country))
		if v != "" && !countryRe.MatchString(v) {
			return engine.InvalidCode("validation.risk.country_code", "country", "paese: codice ISO di due lettere (es. IT)")
		}
		in.Country = &v
	}
	if in.Substitutability != nil {
		v, ok := normSubst(*in.Substitutability)
		if !ok {
			return engine.InvalidValue("substitutability", "sostituibilità non ammessa (facile, media, difficile, impossibile)")
		}
		in.Substitutability = &v
	}
	for _, p := range []*string{in.LegalName, in.ProviderType} {
		if p != nil {
			*p = strings.TrimSpace(*p)
			if len(*p) > 300 {
				return engine.TooLong("legal_name", 300, "testo troppo lungo (massimo 300 caratteri)")
			}
		}
	}
	return nil
}

// CreateProvider crea un fornitore ICT (risk.admin).
func (s *Service) CreateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProviderInput) (*ProviderView, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.Required("name", "il nome del fornitore è obbligatorio")
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if ok, err := core.TypeExists(ctx, tx, core.ProviderType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.risk.providers_not_configured", "type", "i fornitori ICT non sono configurati in questo tenant")
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.ProviderSpace, TypeKey: core.ProviderType, Title: *in.Name,
		BodyText: sqlval.Deref(in.Description), DeferStart: true})
	if err != nil {
		return nil, err
	}
	legal := strings.TrimSpace(sqlval.Deref(in.LegalName))
	if legal == "" {
		legal = strings.TrimSpace(*in.Name)
	}
	if err := risksql.New(tx).InsertProviderExt(ctx, risksql.InsertProviderExtParams{ElementID: el.ID, LegalName: legal}); err != nil {
		return nil, err
	}
	in.LegalName = &legal
	if err := writeProvider(ctx, tx, el.ID, in); err != nil {
		return nil, err
	}
	if err := core.SetOwner(ctx, tx, actor, el.ID, core.RoleProviderOwner, sqlval.Deref(in.OwnerID)); err != nil {
		return nil, err
	}
	for _, a := range in.Applications {
		if _, err := s.LinkApplication(ctx, tx, actor, el.ID, a); err != nil {
			return nil, err
		}
	}
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "ict_provider.create", core.ProviderType, el.ID, nil); err != nil {
		return nil, err
	}
	return s.ProviderView(ctx, tx, actor, el.ID)
}

func writeProvider(ctx context.Context, tx pgx.Tx, id string, in ProviderInput) error {
	return risksql.New(tx).UpdateProviderExt(ctx, risksql.UpdateProviderExtParams{ElementID: id, LegalName: sqlval.Deref(in.LegalName),
		Lei: sqlval.Deref(in.LEI), SetLei: in.LEI != nil, Country: sqlval.Deref(in.Country), SetCountry: in.Country != nil,
		ProviderType: sqlval.Deref(in.ProviderType), SetProviderType: in.ProviderType != nil, IsIntragroup: in.Intragroup,
		Substitutability: sqlval.Deref(in.Substitutability), SetSubstitutability: in.Substitutability != nil})
}

// UpdateProvider modifica il fornitore (risk.admin).
func (s *Service) UpdateProvider(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ProviderInput) (*ProviderView, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.ProviderType)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if in.Name != nil || in.Description != nil {
		if _, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Name, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if err := writeProvider(ctx, tx, el.ID, in); err != nil {
		return nil, err
	}
	if in.OwnerID != nil {
		if err := core.ChangeOwner(ctx, tx, actor, el.ID, core.RoleProviderOwner, *in.OwnerID); err != nil {
			return nil, err
		}
	}
	if err := core.Audited(ctx, tx, actor, "ict_provider.update", core.ProviderType, el.ID, nil); err != nil {
		return nil, err
	}
	return s.ProviderView(ctx, tx, actor, el.ID)
}

// LinkApplication collega un'applicazione al fornitore (provided_by: applicazione → fornitore).
func (s *Service) LinkApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, appRef string) (*ProviderView, error) {
	if err := core.RequireAdmin(actor); err != nil {
		return nil, err
	}
	p, err := s.ResolveTyped(ctx, tx, actor, providerRef, core.ProviderType)
	if err != nil {
		return nil, err
	}
	app, err := s.ResolveTyped(ctx, tx, actor, appRef, core.AppType)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("application", "application", "applicazione %q inesistente", appRef)
	}
	if err != nil {
		return nil, err
	}
	if _, err := core.Relate(ctx, tx, actor, core.RelProvidedBy, app.ID, p.ID); err != nil {
		return nil, err
	}
	return s.ProviderView(ctx, tx, actor, p.ID)
}

// UnlinkApplication toglie il collegamento (e l'applicazione dai contratti del fornitore).
func (s *Service) UnlinkApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, appRef string) error {
	if err := core.RequireAdmin(actor); err != nil {
		return err
	}
	p, err := s.ResolveTyped(ctx, tx, actor, providerRef, core.ProviderType)
	if err != nil {
		return err
	}
	app, err := s.ResolveTyped(ctx, tx, actor, appRef, core.AppType)
	if err != nil {
		return err
	}
	if err := risksql.New(tx).DeleteContractApplications(ctx, risksql.DeleteContractApplicationsParams{ProviderElementID: p.ID, ApplicationID: app.ID}); err != nil {
		return err
	}
	return core.Unrelate(ctx, tx, actor, core.RelProvidedBy, app.ID, p.ID)
}

// providerStats: fornitori critici con il motivo (applicazioni con funzione critica servite, o contratti
// che dichiarano una funzione critica).
type providerStats struct {
	CriticalApps     int
	CriticalContract bool
	Contracts        int
	NextEnd          *time.Time
}

// Critical dice se il fornitore è critico: serve almeno un'applicazione critica o un contratto critico.
func (ps providerStats) Critical() bool { return ps.CriticalApps > 0 || ps.CriticalContract }

func statsFromRow(r risksql.ProviderStatsRow) providerStats {
	return providerStats{CriticalApps: int(r.CriticalApps), CriticalContract: r.CriticalContract, Contracts: int(r.Contracts), NextEnd: r.NextEnd}
}

// StatsOf conta applicazioni e contratti da cui dipende la criticità del fornitore; ErrNotFound se non esiste.
func StatsOf(ctx context.Context, tx pgx.Tx, providerID string) (providerStats, error) {
	rows, err := risksql.New(tx).ProviderStats(ctx, &providerID)
	if err != nil {
		return providerStats{}, err
	}
	if len(rows) == 0 {
		return providerStats{}, engine.ErrNotFound
	}
	return statsFromRow(rows[0]), nil
}

// Provider è un fornitore nell'elenco.
type Provider struct {
	ID               string   `json:"id"`
	Key              string   `json:"key"`
	Name             string   `json:"name"`
	Phase            string   `json:"phase"`
	LegalName        string   `json:"legal_name"`
	LEI              *string  `json:"lei"`
	Country          *string  `json:"country"`
	ProviderType     *string  `json:"provider_type"`
	Intragroup       bool     `json:"is_intragroup"`
	Substitutability *string  `json:"substitutability"`
	SubstName        string   `json:"substitutability_name"`
	Critical         bool     `json:"critical"`
	CriticalReason   string   `json:"critical_reason"`
	CriticalApps     int      `json:"critical_applications"`
	Contracts        int      `json:"contracts"`
	NextEnd          *string  `json:"next_contract_end"`
	Applications     []string `json:"applications"`
}

// providerFromRow è il fornitore dell'elenco, senza criticità né applicazioni (le aggiunge il chiamante).
func providerFromRow(r risksql.ProviderRowsRow) Provider {
	p := Provider{ID: r.ID, Key: r.Key, Name: r.Name, Phase: r.Phase, LegalName: r.LegalName, LEI: r.Lei, Country: r.Country,
		ProviderType: r.ProviderType, Intragroup: r.Intragroup, Substitutability: r.Substitutability, Applications: []string{}}
	if p.Substitutability != nil {
		p.SubstName = Substitutability[*p.Substitutability]
	}
	return p
}

func reasonOf(st providerStats) string {
	switch {
	case st.CriticalApps == 1 && st.CriticalContract:
		return "serve un'applicazione con funzione critica e un contratto la dichiara"
	case st.CriticalApps > 1 && st.CriticalContract:
		return fmt.Sprintf("serve %d applicazioni con funzione critica e un contratto la dichiara", st.CriticalApps)
	case st.CriticalApps == 1:
		return "serve un'applicazione che supporta una funzione critica"
	case st.CriticalApps > 1:
		return fmt.Sprintf("serve %d applicazioni che supportano funzioni critiche", st.CriticalApps)
	case st.CriticalContract:
		return "un contratto dichiara il supporto a una funzione critica"
	}
	return ""
}

// providerNames: del fornitore, a chi non ha provider.read, resta il nome dove serve a lavorare (il
// fornitore di un work package, quelli di un'applicazione): chiave e nome, senza sede, criticità, contratti.
func (s *Service) providerNames(ctx context.Context, tx pgx.Tx, q string, critical bool) ([]Provider, error) {
	out := []Provider{}
	if critical {
		return out, nil
	}
	rows, err := risksql.New(tx).ProviderNames(ctx, strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, Provider{ID: r.ID, Key: r.Key, Name: r.Name, Applications: []string{}})
	}
	return out, nil
}

// Providers elenca i fornitori con la criticità calcolata (provider.read; senza, solo chiave e nome). critical = solo i critici.
func (s *Service) Providers(ctx context.Context, tx pgx.Tx, actor engine.Actor, q string, critical bool) ([]Provider, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.SeesAll(actor, core.ProviderType) {
		return s.providerNames(ctx, tx, q, critical)
	}
	qs := risksql.New(tx)
	rows, err := qs.ProviderRows(ctx, risksql.ProviderRowsParams{Search: strings.TrimSpace(q)})
	if err != nil {
		return nil, err
	}
	srows, err := qs.ProviderStats(ctx, nil)
	if err != nil {
		return nil, err
	}
	stats := make(map[string]providerStats, len(srows))
	for _, r := range srows {
		stats[r.ID] = statsFromRow(r)
	}
	arows, err := qs.ProviderApplicationTitles(ctx, core.RelProvidedBy)
	if err != nil {
		return nil, err
	}
	apps := map[string][]string{}
	for _, r := range arows {
		apps[r.ProviderID] = append(apps[r.ProviderID], r.Title)
	}
	out := []Provider{}
	for _, row := range rows {
		p := providerFromRow(row)
		st := stats[p.ID]
		p.Critical, p.CriticalReason, p.CriticalApps, p.Contracts, p.NextEnd = st.Critical(), reasonOf(st), st.CriticalApps, st.Contracts, core.DateStr(st.NextEnd)
		if a := apps[p.ID]; a != nil {
			p.Applications = a
		}
		if critical && !p.Critical {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// ProviderView è la pagina del fornitore.
type ProviderView struct {
	Provider
	Element  *engine.Element `json:"element"`
	OwnerID  *string         `json:"owner_id"`
	Owner    *string         `json:"owner"`
	Apps     []core.Ref      `json:"application_refs"`
	Risks    []core.Ref      `json:"risks"`
	Contract []Contract      `json:"contract_list"`
	Can      map[string]bool `json:"can"`
}

// ProviderView restituisce il fornitore con contratti, applicazioni e rischi.
func (s *Service) ProviderView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ProviderView, error) {
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.ProviderType)
	if err != nil {
		return nil, err
	}
	rows, err := risksql.New(tx).ProviderRows(ctx, risksql.ProviderRowsParams{ElementID: &el.ID})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, engine.ErrNotFound
	}
	v := &ProviderView{Provider: providerFromRow(rows[0]), Element: el, Can: map[string]bool{"edit": actor.Has(core.PermAdmin)}}
	st, err := StatsOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	v.Critical, v.CriticalReason, v.CriticalApps, v.Contracts, v.NextEnd = st.Critical(), reasonOf(st), st.CriticalApps, st.Contracts, core.DateStr(st.NextEnd)
	if v.Apps, err = core.TargetsOf(ctx, tx, core.RelProvidedBy, el.ID, false); err != nil {
		return nil, err
	}
	for _, a := range v.Apps {
		v.Applications = append(v.Applications, a.Title)
	}
	if v.Risks, err = core.TargetsOf(ctx, tx, core.RelRiskOf, el.ID, false); err != nil {
		return nil, err
	}
	if v.Contract, err = s.Contracts(ctx, tx, actor, el.ID, false); err != nil {
		return nil, err
	}
	if v.OwnerID, v.Owner, err = core.HolderName(ctx, tx, el.ID, core.RoleProviderOwner); err != nil {
		return nil, err
	}
	return v, nil
}

// ProviderFacts calcola i fatti del fornitore per le regole.
func (s *Service) ProviderFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	st, err := StatsOf(ctx, tx, el.ID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	row, err := risksql.New(tx).ProviderFactsRow(ctx, el.ID)
	if err != nil {
		return err
	}
	country, subst, intragroup := row.Country, row.Substitutability, row.IsIntragroup
	f.Set("critical", st.Critical())
	f.Set("critical_functions", st.CriticalApps)
	f.Set("contracts", st.Contracts)
	f.Set("contract_end", st.NextEnd)
	f.Set("country", country)
	f.Set("intragroup", intragroup)
	if subst != nil {
		f.Set("substitutability", *subst, Substitutability[*subst])
	}
	apps, err := core.TargetsOf(ctx, tx, core.RelProvidedBy, el.ID, false)
	if err != nil {
		return err
	}
	var names []any
	for _, a := range apps {
		names = append(names, a.Title, a.Key)
	}
	f.Set("applications", names...)
	return nil
}

// AppFacts: sull'applicazione, i fornitori ICT da cui dipende e i rischi oltre la soglia.
func (s *Service) AppFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	provs, err := core.TargetsOf(ctx, tx, core.RelProvidedBy, el.ID, true)
	if err != nil {
		return err
	}
	var names []any
	for _, p := range provs {
		names = append(names, p.Title, p.Key)
	}
	f.Set("ict_suppliers", names...)
	over, err := risksql.New(tx).ApplicationRisksOverThreshold(ctx, risksql.ApplicationRisksOverThresholdParams{ElementID: el.ID, RelKey: core.RelRiskOf})
	if err != nil {
		return err
	}
	f.Set("risks_over_threshold", int(over))
	return nil
}

// NotifyContract avvisa il referente del fornitore e il gruppo Risk management.
func (s *Service) NotifyContract(ctx context.Context, tx pgx.Tx, c Contract) error {
	members, groups, err := RoleHolders(ctx, tx, c.ProviderID, core.RoleProviderOwner)
	if err != nil {
		return err
	}
	gid, err := risksql.New(tx).GroupIDByName(ctx, core.GroupRisk)
	if err == nil {
		groups = append(groups, gid)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: c.ProviderID, Members: members, Groups: groups},
		ContractExpiring{Event: "contract_expiring", Contract: c.Reference, Provider: c.Provider, EndDate: sqlval.Deref(c.EndDate)})
	return err
}
