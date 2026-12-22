package risk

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
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/sqlval"
)

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"regia/internal/platform/db"
	"slices"
	"strconv"
)

// Fornitori ICT e registro delle informazioni (DORA, art. 28): anagrafica del fornitore,
// contratti con servizi, funzioni supportate, criticità, ubicazione dei dati, subappalti,
// strategia di uscita e date; applicazioni servite (relazione provided_by). Un fornitore è
// "critico" se serve un'applicazione che supporta una funzione critica o importante, oppure
// se un suo contratto lo dichiara: è un fatto calcolato, non un dato inserito.

var leiRe = regexp.MustCompile(`^[A-Z0-9]{18}[0-9]{2}$`)

var countryRe = regexp.MustCompile(`^[A-Z]{2}$`)

var substitutability = map[string]string{"easy": "facile", "medium": "media", "hard": "difficile", "none": "impossibile"}

func normSubst(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range substitutability {
		if s == en || s == it {
			return en, true
		}
	}
	return "", false
}

var critNames = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}

func normCriticality(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", true
	}
	for en, it := range critNames {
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
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.Required("name", "il nome del fornitore è obbligatorio")
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if ok, err := typeExists(ctx, tx, ProviderType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.risk.providers_not_configured", "type", "i fornitori ICT non sono configurati in questo tenant")
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: ProviderSpace, TypeKey: ProviderType, Title: *in.Name,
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
	if err := setOwner(ctx, tx, actor, el.ID, RoleProviderOwner, sqlval.Deref(in.OwnerID)); err != nil {
		return nil, err
	}
	for _, a := range in.Applications {
		if _, err := s.LinkApplication(ctx, tx, actor, el.ID, a); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "ict_provider.create", ProviderType, el.ID, nil); err != nil {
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
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	el, err := s.resolveTyped(ctx, tx, actor, ref, ProviderType)
	if err != nil {
		return nil, err
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if in.Name != nil || in.Description != nil {
		if _, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: el.Version, Title: in.Name, BodyText: in.Description}); err != nil {
			return nil, err
		}
	}
	if err := writeProvider(ctx, tx, el.ID, in); err != nil {
		return nil, err
	}
	if in.OwnerID != nil {
		if err := changeOwner(ctx, tx, actor, el.ID, RoleProviderOwner, *in.OwnerID); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, actor, "ict_provider.update", ProviderType, el.ID, nil); err != nil {
		return nil, err
	}
	return s.ProviderView(ctx, tx, actor, el.ID)
}

// LinkApplication collega un'applicazione al fornitore (provided_by: applicazione → fornitore).
func (s *Service) LinkApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, appRef string) (*ProviderView, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	p, err := s.resolveTyped(ctx, tx, actor, providerRef, ProviderType)
	if err != nil {
		return nil, err
	}
	app, err := s.resolveTyped(ctx, tx, actor, appRef, AppType)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, engine.NotFound("application", "application", "applicazione %q inesistente", appRef)
	}
	if err != nil {
		return nil, err
	}
	if _, err := relate(ctx, tx, actor, RelProvidedBy, app.ID, p.ID); err != nil {
		return nil, err
	}
	return s.ProviderView(ctx, tx, actor, p.ID)
}

// UnlinkApplication toglie il collegamento (e l'applicazione dai contratti del fornitore).
func (s *Service) UnlinkApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, appRef string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	p, err := s.resolveTyped(ctx, tx, actor, providerRef, ProviderType)
	if err != nil {
		return err
	}
	app, err := s.resolveTyped(ctx, tx, actor, appRef, AppType)
	if err != nil {
		return err
	}
	if err := risksql.New(tx).DeleteContractApplications(ctx, risksql.DeleteContractApplicationsParams{ProviderElementID: p.ID, ApplicationID: app.ID}); err != nil {
		return err
	}
	return unrelate(ctx, tx, actor, RelProvidedBy, app.ID, p.ID)
}

// providerStats: fornitori critici con il motivo (applicazioni con funzione critica servite, o contratti
// che dichiarano una funzione critica).
type providerStats struct {
	CriticalApps     int
	CriticalContract bool
	Contracts        int
	NextEnd          *time.Time
}

func (ps providerStats) critical() bool { return ps.CriticalApps > 0 || ps.CriticalContract }

func statsFromRow(r risksql.ProviderStatsRow) providerStats {
	return providerStats{CriticalApps: int(r.CriticalApps), CriticalContract: r.CriticalContract, Contracts: int(r.Contracts), NextEnd: r.NextEnd}
}

func statsOf(ctx context.Context, tx pgx.Tx, providerID string) (providerStats, error) {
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
		p.SubstName = substitutability[*p.Substitutability]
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
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !seesAll(actor, ProviderType) {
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
	arows, err := qs.ProviderApplicationTitles(ctx, RelProvidedBy)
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
		p.Critical, p.CriticalReason, p.CriticalApps, p.Contracts, p.NextEnd = st.critical(), reasonOf(st), st.CriticalApps, st.Contracts, dateStr(st.NextEnd)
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

// Contract è un contratto ICT.
type Contract struct {
	ID                 string          `json:"id"`
	ProviderID         string          `json:"provider_id"`
	ProviderKey        string          `json:"provider_key"`
	Provider           string          `json:"provider"`
	Reference          string          `json:"reference"`
	ServiceType        string          `json:"service_type"`
	Services           string          `json:"services"`
	Functions          string          `json:"functions"`
	CriticalFunction   bool            `json:"supports_critical_function"`
	Criticality        *string         `json:"criticality"`
	CriticalityName    string          `json:"criticality_name"`
	StartDate          *string         `json:"start_date"`
	EndDate            *string         `json:"end_date"`
	NoticeDays         *int            `json:"notice_days"`
	AnnualCostCents    *int64          `json:"annual_cost_cents"`
	Currency           *string         `json:"currency"`
	DataLocations      []string        `json:"data_locations"`
	ProcessingLocation []string        `json:"processing_locations"`
	Subcontractors     []Subcontractor `json:"subcontractors"`
	ExitStrategy       string          `json:"exit_strategy"`
	ExitTestedOn       *string         `json:"exit_tested_on"`
	GoverningLaw       *string         `json:"governing_law"`
	AutoRenewal        bool            `json:"auto_renewal"`
	RTOMinutes         *int            `json:"rto_minutes"`
	RPOMinutes         *int            `json:"rpo_minutes"`
	Applications       []Ref           `json:"applications"`
	// Entities: le entità del registro che usano il contratto (entities.go).
	Entities  []EntityRef `json:"entities"`
	DaysToEnd *int        `json:"days_to_end"`
	Expiring  bool        `json:"expiring"`
	Expired   bool        `json:"expired"`
}

// Subcontractor è un subappaltatore della catena di fornitura.
type Subcontractor struct {
	Name    string `json:"name"`
	Country string `json:"country,omitempty"`
	Service string `json:"service,omitempty"`
	LEI     string `json:"lei,omitempty"`
}

// selectContract e scanContracts servono ancora a deadlines.go, che aggiunge il proprio filtro al testo: le
// righe finiscono nello stesso percorso delle query tipizzate (completeContracts).
const selectContract = `
	select c.id::text, c.provider_element_id::text, e.ref, e.title, c.reference, c.service_type, c.services, c.functions,
	       c.supports_critical_function, c.criticality, c.start_date, c.end_date, c.notice_days, c.annual_cost_cents, c.currency::text,
	       c.data_locations, c.processing_locations, c.subcontractors, c.exit_strategy, c.exit_tested_on, c.governing_law, c.auto_renewal,
	       c.rto_minutes, c.rpo_minutes
	from ict_contracts c
	join elements e on e.tenant_id = c.tenant_id and e.id = c.provider_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id`

func (s *Service) scanContracts(ctx context.Context, tx pgx.Tx, rows pgx.Rows, noticeDays int) ([]Contract, error) {
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (risksql.ContractsRow, error) {
		var c risksql.ContractsRow
		err := r.Scan(&c.ID, &c.ProviderID, &c.ProviderKey, &c.Provider, &c.Reference, &c.ServiceType, &c.Services, &c.Functions,
			&c.CriticalFunction, &c.Criticality, &c.StartDate, &c.EndDate, &c.NoticeDays, &c.AnnualCostCents, &c.Currency,
			&c.DataLocations, &c.ProcessingLocations, &c.Subcontractors, &c.ExitStrategy, &c.ExitTestedOn, &c.GoverningLaw, &c.AutoRenewal,
			&c.RtoMinutes, &c.RpoMinutes)
		return c, err
	})
	if err != nil {
		return nil, err
	}
	return s.completeContracts(ctx, tx, list, noticeDays)
}

// completeContracts trasforma le righe in contratti con scadenze calcolate, applicazioni ed entità.
func (s *Service) completeContracts(ctx context.Context, tx pgx.Tx, rows []risksql.ContractsRow, noticeDays int) ([]Contract, error) {
	out := make([]Contract, 0, len(rows))
	for _, r := range rows {
		c, err := s.contractOf(r, noticeDays)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	q := risksql.New(tx)
	for i := range out {
		apps, err := q.ContractApplications(ctx, out[i].ID)
		if out[i].Applications, err = refs(apps, err); err != nil {
			return nil, err
		}
		if out[i].Entities, err = contractEntities(ctx, tx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) contractOf(r risksql.ContractsRow, noticeDays int) (Contract, error) {
	c := Contract{ID: r.ID, ProviderID: r.ProviderID, ProviderKey: r.ProviderKey, Provider: r.Provider, Reference: r.Reference,
		ServiceType: r.ServiceType, Services: r.Services, Functions: r.Functions, CriticalFunction: r.CriticalFunction, Criticality: r.Criticality,
		StartDate: dateStr(r.StartDate), EndDate: dateStr(r.EndDate), NoticeDays: convertPtr[int32, int](r.NoticeDays), AnnualCostCents: r.AnnualCostCents,
		Currency: r.Currency, DataLocations: r.DataLocations, ProcessingLocation: r.ProcessingLocations, ExitStrategy: r.ExitStrategy,
		ExitTestedOn: dateStr(r.ExitTestedOn), GoverningLaw: r.GoverningLaw, AutoRenewal: r.AutoRenewal,
		RTOMinutes: convertPtr[int32, int](r.RtoMinutes), RPOMinutes: convertPtr[int32, int](r.RpoMinutes)}
	if c.Criticality != nil {
		c.CriticalityName = critNames[*c.Criticality]
	}
	if err := json.Unmarshal(r.Subcontractors, &c.Subcontractors); err != nil {
		return c, err
	}
	if r.EndDate != nil {
		d := int(r.EndDate.Sub(s.today()).Hours() / 24)
		c.DaysToEnd = &d
		window := noticeDays
		if c.NoticeDays != nil {
			window += *c.NoticeDays
		}
		c.Expired = d < 0
		c.Expiring = d >= 0 && d <= window
	}
	return c, nil
}

// ContractInput crea o modifica un contratto. Nella modifica solo i campi valorizzati cambiano.
type ContractInput struct {
	Reference           *string          `json:"reference"`
	ServiceType         *string          `json:"service_type"`
	Services            *string          `json:"services"`
	Functions           *string          `json:"functions"`
	CriticalFunction    *bool            `json:"supports_critical_function"`
	Criticality         *string          `json:"criticality"`
	StartDate           *string          `json:"start_date"`
	EndDate             *string          `json:"end_date"`
	NoticeDays          *int             `json:"notice_days"`
	AnnualCostCents     *int64           `json:"annual_cost_cents"`
	Currency            *string          `json:"currency"`
	DataLocations       []string         `json:"data_locations"`
	ProcessingLocations []string         `json:"processing_locations"`
	Subcontractors      *[]Subcontractor `json:"subcontractors"`
	ExitStrategy        *string          `json:"exit_strategy"`
	ExitTestedOn        *string          `json:"exit_tested_on"`
	GoverningLaw        *string          `json:"governing_law"`
	AutoRenewal         *bool            `json:"auto_renewal"`
	Applications        *[]string        `json:"applications"`
	// Entities: le entità del registro che usano il contratto, per id o LEI (sostituisce l'elenco).
	Entities *[]string `json:"entities"`
	// Impegno contrattuale di ripristino (continuità operativa): presente e null = cancellato.
	RTOMinutes optMinutes `json:"rto_minutes"`
	RPOMinutes optMinutes `json:"rpo_minutes"`
	// Clear: i numeri da svuotare, per nome (notice_days, annual_cost_cents). Un numero che manca dalla modifica
	// resta com'è: per toglierlo va detto qui.
	Clear []string `json:"clear,omitempty"`
}

// optMinutes distingue un campo assente da uno messo a null.
type optMinutes struct {
	Set bool
	V   *int
}

func (o *optMinutes) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.V)
}

func countries(field string, in []string) ([]string, error) {
	if in == nil {
		return nil, nil
	}
	out := []string{}
	for _, c := range in {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		if !countryRe.MatchString(c) {
			return nil, engine.InvalidParams("validation.risk.country_code_value", field, map[string]any{"country": c}, "paese %q: codice ISO di due lettere (es. IT, DE)", c)
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// SaveContract crea (id vuoto) o modifica un contratto del fornitore (risk.admin).
func (s *Service) SaveContract(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, id string, in ContractInput) (*Contract, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	id, providerID, err := s.openContract(ctx, tx, actor, providerRef, id, in)
	if err != nil {
		return nil, err
	}
	// Validazioni.
	w, err := prepareContractWrite(&in)
	if err != nil {
		return nil, err
	}
	err = risksql.New(tx).UpdateContract(ctx, risksql.UpdateContractParams{ID: id, Reference: sqlval.Deref(in.Reference),
		ServiceType: trimPtr(in.ServiceType), Services: trimPtr(in.Services), Functions: trimPtr(in.Functions), CriticalFunction: in.CriticalFunction,
		Criticality: in.Criticality, SetStart: in.StartDate != nil, StartDate: w.start, SetEnd: in.EndDate != nil, EndDate: w.end,
		NoticeDays: convertPtr[int, int32](in.NoticeDays), AnnualCostCents: in.AnnualCostCents, Currency: in.Currency,
		DataLocations: w.dl, ProcessingLocations: w.pl, Subcontractors: w.subs, ExitStrategy: trimPtr(in.ExitStrategy),
		SetExitTested: in.ExitTestedOn != nil, ExitTestedOn: w.tested, GoverningLaw: trimPtr(in.GoverningLaw), AutoRenewal: in.AutoRenewal, Clear: w.clear})
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "ict_contracts_dates"):
			return nil, engine.InvalidCode("validation.risk.contract_end_before_start", "end_date", "la fine del contratto è prima dell'inizio")
		case strings.Contains(err.Error(), "ict_contracts_reference_uq"):
			return nil, engine.Duplicate("reference", "c'è già un contratto con questo riferimento")
		}
		return nil, err
	}
	if err := saveRecoveryMinutes(ctx, risksql.New(tx), id, in); err != nil {
		return nil, err
	}
	if err := s.saveContractLinks(ctx, tx, actor, id, providerID, in); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, providerID, actor.MemberID, "contract", "saved", contractSaved{Contract: id, Reference: sqlval.Deref(in.Reference)}, nil); err != nil {
		return nil, err
	}
	if err := auditedValue(ctx, tx, actor, "ict_contract.save", "ict_contract", id, contractProvider{Provider: providerID}); err != nil {
		return nil, err
	}
	return s.contract(ctx, tx, id)
}

func (s *Service) contract(ctx context.Context, tx pgx.Tx, id string) (*Contract, error) {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := risksql.New(tx).Contracts(ctx, risksql.ContractsParams{ID: &id})
	if err != nil {
		return nil, err
	}
	list, err := s.completeContracts(ctx, tx, rows, st.ContractNoticeDays)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// DeleteContract cancella un contratto (risk.admin): resta la voce nella storia del fornitore.
func (s *Service) DeleteContract(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	gone, err := risksql.New(tx).DeleteContract(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, gone.ProviderID, actor.MemberID, "contract", "deleted", nil, contractRef{Reference: gone.Reference}); err != nil {
		return err
	}
	return auditedValue(ctx, tx, actor, "ict_contract.delete", "ict_contract", id, contractProvider{Provider: gone.ProviderID})
}

// Contracts elenca i contratti (provider.read); expiring = solo quelli in scadenza o scaduti. Chi non legge i
// fornitori vede i contratti del solo fornitore indicato, se lo può aprire (ne è il referente).
func (s *Service) Contracts(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerID string, expiring bool) ([]Contract, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	if !seesAll(actor, ProviderType) {
		if providerID == "" {
			return nil, engine.ErrForbidden
		}
		if ok, err := s.eng.CanRead(ctx, tx, actor, providerID); err != nil || !ok {
			return nil, errors.Join(err, engine.ErrForbidden)
		}
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := risksql.New(tx).Contracts(ctx, risksql.ContractsParams{ProviderID: providerID})
	if err != nil {
		return nil, err
	}
	list, err := s.completeContracts(ctx, tx, rows, st.ContractNoticeDays)
	if err != nil || !expiring {
		return list, err
	}
	out := []Contract{}
	for _, c := range list {
		if c.Expiring || c.Expired {
			out = append(out, c)
		}
	}
	return out, nil
}

// ProviderView è la pagina del fornitore.
type ProviderView struct {
	Provider
	Element  *engine.Element `json:"element"`
	OwnerID  *string         `json:"owner_id"`
	Owner    *string         `json:"owner"`
	Apps     []Ref           `json:"application_refs"`
	Risks    []Ref           `json:"risks"`
	Contract []Contract      `json:"contract_list"`
	Can      map[string]bool `json:"can"`
}

// ProviderView restituisce il fornitore con contratti, applicazioni e rischi.
func (s *Service) ProviderView(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ProviderView, error) {
	el, err := s.resolveTyped(ctx, tx, actor, ref, ProviderType)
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
	v := &ProviderView{Provider: providerFromRow(rows[0]), Element: el, Can: map[string]bool{"edit": actor.Has(PermAdmin)}}
	st, err := statsOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	v.Critical, v.CriticalReason, v.CriticalApps, v.Contracts, v.NextEnd = st.critical(), reasonOf(st), st.CriticalApps, st.Contracts, dateStr(st.NextEnd)
	if v.Apps, err = targetsOf(ctx, tx, RelProvidedBy, el.ID, false); err != nil {
		return nil, err
	}
	for _, a := range v.Apps {
		v.Applications = append(v.Applications, a.Title)
	}
	if v.Risks, err = targetsOf(ctx, tx, RelRiskOf, el.ID, false); err != nil {
		return nil, err
	}
	if v.Contract, err = s.Contracts(ctx, tx, actor, el.ID, false); err != nil {
		return nil, err
	}
	if v.OwnerID, v.Owner, err = holderName(ctx, tx, el.ID, RoleProviderOwner); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Service) providerFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	st, err := statsOf(ctx, tx, el.ID)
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
	f.Set("critical", st.critical())
	f.Set("critical_functions", st.CriticalApps)
	f.Set("contracts", st.Contracts)
	f.Set("contract_end", st.NextEnd)
	f.Set("country", country)
	f.Set("intragroup", intragroup)
	if subst != nil {
		f.Set("substitutability", *subst, substitutability[*subst])
	}
	apps, err := targetsOf(ctx, tx, RelProvidedBy, el.ID, false)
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

// appFacts: sull'applicazione, i fornitori ICT da cui dipende e i rischi oltre la soglia.
func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	provs, err := targetsOf(ctx, tx, RelProvidedBy, el.ID, true)
	if err != nil {
		return err
	}
	var names []any
	for _, p := range provs {
		names = append(names, p.Title, p.Key)
	}
	f.Set("ict_suppliers", names...)
	over, err := risksql.New(tx).ApplicationRisksOverThreshold(ctx, risksql.ApplicationRisksOverThresholdParams{ElementID: el.ID, RelKey: RelRiskOf})
	if err != nil {
		return err
	}
	f.Set("risks_over_threshold", int(over))
	return nil
}

// ---------------------------------------------------------------------------
// Registro delle informazioni: colonne e export

// ColumnInfo descrive una colonna disponibile per l'export del registro.
type ColumnInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
	Help  string `json:"help,omitempty"`
}

type colDef struct {
	ColumnInfo
	value func(r registerRow) string
}

type registerRow struct {
	p Provider
	c *Contract
	// e: l'entità della riga (grain entity ed entity_contract); holder: chi tiene il registro.
	e      *Entity
	holder *Entity
	// byID: le entità del registro, per leggere quelle di un contratto.
	byID map[string]*Entity
}

// ev scrive un valore dell'entità: quello dell'entità della riga, oppure quelli delle entità che
// usano il contratto della riga, separati da una virgola come le applicazioni.
func ev(r registerRow, f func(*Entity) string) string {
	if r.e != nil {
		return f(r.e)
	}
	if r.c == nil {
		return ""
	}
	var out []string
	for _, ref := range r.c.Entities {
		if e := r.byID[ref.ID]; e != nil {
			out = append(out, f(e))
		}
	}
	return strings.Join(out, ", ")
}

func hv(r registerRow, f func(*Entity) string) string {
	if r.holder == nil {
		return ""
	}
	return f(r.holder)
}

func yesNo(b bool) string {
	if b {
		return "sì"
	}
	return "no"
}

func appNames(c *Contract, f func(Ref) string) string {
	if c == nil {
		return ""
	}
	var out []string
	for _, a := range c.Applications {
		if v := f(a); v != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, ", ")
}

func cv(c *Contract, f func(*Contract) string) string {
	if c == nil {
		return ""
	}
	return f(c)
}

// Il catalogo delle colonne segue la struttura del registro delle informazioni (entità,
// accordi contrattuali, fornitori, funzioni, catena di subfornitura), con nomi nostri.
var columnList = []colDef{
	{ColumnInfo{"register.lei", "LEI dell'entità che tiene il registro", "Entità", ""}, func(r registerRow) string { return hv(r, func(e *Entity) string { return e.LEI }) }},
	{ColumnInfo{"register.name", "Entità che tiene il registro", "Entità", ""}, func(r registerRow) string { return hv(r, func(e *Entity) string { return e.Name }) }},
	{ColumnInfo{"entity.lei", "LEI dell'entità", "Entità", "Per contratto: le entità che lo usano"}, func(r registerRow) string { return ev(r, func(e *Entity) string { return e.LEI }) }},
	{ColumnInfo{"entity.name", "Nome dell'entità", "Entità", "Per contratto: le entità che lo usano"}, func(r registerRow) string { return ev(r, func(e *Entity) string { return e.Name }) }},
	{ColumnInfo{"entity.country", "Paese dell'entità", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return sqlval.Deref(e.Country) }) }},
	{ColumnInfo{"entity.type", "Tipo di entità", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return e.EntityType }) }},
	{ColumnInfo{"entity.authority", "Autorità competente", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return e.CompetentAuthority }) }},
	{ColumnInfo{"entity.included_on", "Data di inclusione nel perimetro", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return sqlval.Deref(e.IncludedOn) }) }},
	{ColumnInfo{"entity.excluded_on", "Data di esclusione dal perimetro", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return sqlval.Deref(e.ExcludedOn) }) }},
	{ColumnInfo{"entity.parent_lei", "LEI dell'entità madre", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return sqlval.Deref(e.ParentLEI) }) }},
	{ColumnInfo{"entity.parent_name", "Entità madre", "Entità", ""}, func(r registerRow) string { return ev(r, func(e *Entity) string { return e.ParentName }) }},
	{ColumnInfo{"contract.reference", "Riferimento del contratto", "Accordo contrattuale", "Identificativo interno dell'accordo"}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.Reference }) }},
	{ColumnInfo{"contract.service_type", "Tipo di servizio ICT", "Accordo contrattuale", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.ServiceType }) }},
	{ColumnInfo{"contract.services", "Servizi forniti", "Accordo contrattuale", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.Services }) }},
	{ColumnInfo{"contract.start", "Data di inizio", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return sqlval.Deref(c.StartDate) })
	}},
	{ColumnInfo{"contract.end", "Data di scadenza", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return sqlval.Deref(c.EndDate) })
	}},
	{ColumnInfo{"contract.notice_days", "Preavviso di disdetta (giorni)", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string {
			if c.NoticeDays == nil {
				return ""
			}
			return strconv.Itoa(*c.NoticeDays)
		})
	}},
	{ColumnInfo{"contract.auto_renewal", "Rinnovo automatico", "Accordo contrattuale", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return yesNo(c.AutoRenewal) }) }},
	{ColumnInfo{"contract.annual_cost", "Costo annuo", "Accordo contrattuale", "In unità della valuta, con due decimali"}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string {
			if c.AnnualCostCents == nil {
				return ""
			}
			return fmt.Sprintf("%d,%02d", *c.AnnualCostCents/100, *c.AnnualCostCents%100)
		})
	}},
	{ColumnInfo{"contract.currency", "Valuta", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return sqlval.Deref(c.Currency) })
	}},
	{ColumnInfo{"contract.governing_law", "Legge applicabile", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return sqlval.Deref(c.GoverningLaw) })
	}},
	{ColumnInfo{"contract.data_locations", "Paesi di conservazione dei dati", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return strings.Join(c.DataLocations, ", ") })
	}},
	{ColumnInfo{"contract.processing_locations", "Paesi di trattamento dei dati", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return strings.Join(c.ProcessingLocation, ", ") })
	}},
	{ColumnInfo{"contract.exit_strategy", "Strategia di uscita", "Accordo contrattuale", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.ExitStrategy }) }},
	{ColumnInfo{"contract.exit_tested", "Strategia di uscita provata il", "Accordo contrattuale", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string { return sqlval.Deref(c.ExitTestedOn) })
	}},
	{ColumnInfo{"functions.description", "Funzioni supportate", "Funzioni", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.Functions }) }},
	{ColumnInfo{"functions.critical", "Supporta una funzione critica o importante", "Funzioni", "Dichiarato nel contratto o derivato dalle applicazioni"}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string {
			crit := c.CriticalFunction
			for _, a := range c.Applications {
				crit = crit || a.Critical
			}
			return yesNo(crit)
		})
	}},
	{ColumnInfo{"functions.criticality", "Criticità del servizio", "Funzioni", ""}, func(r registerRow) string { return cv(r.c, func(c *Contract) string { return c.CriticalityName }) }},
	{ColumnInfo{"applications.names", "Applicazioni servite", "Funzioni", ""}, func(r registerRow) string { return appNames(r.c, func(a Ref) string { return a.Title }) }},
	{ColumnInfo{"applications.keys", "Chiavi delle applicazioni", "Funzioni", ""}, func(r registerRow) string { return appNames(r.c, func(a Ref) string { return a.Key }) }},
	{ColumnInfo{"applications.critical", "Applicazioni con funzione critica", "Funzioni", ""}, func(r registerRow) string {
		return appNames(r.c, func(a Ref) string {
			if a.Critical {
				return a.Title
			}
			return ""
		})
	}},
	{ColumnInfo{"provider.key", "Chiave del fornitore", "Fornitore", ""}, func(r registerRow) string { return r.p.Key }},
	{ColumnInfo{"provider.name", "Fornitore", "Fornitore", ""}, func(r registerRow) string { return r.p.Name }},
	{ColumnInfo{"provider.legal_name", "Ragione sociale", "Fornitore", ""}, func(r registerRow) string { return r.p.LegalName }},
	{ColumnInfo{"provider.lei", "Codice LEI", "Fornitore", ""}, func(r registerRow) string { return sqlval.Deref(r.p.LEI) }},
	{ColumnInfo{"provider.country", "Paese della sede", "Fornitore", ""}, func(r registerRow) string { return sqlval.Deref(r.p.Country) }},
	{ColumnInfo{"provider.type", "Tipo di fornitore", "Fornitore", ""}, func(r registerRow) string { return sqlval.Deref(r.p.ProviderType) }},
	{ColumnInfo{"provider.intragroup", "Intragruppo", "Fornitore", ""}, func(r registerRow) string { return yesNo(r.p.Intragroup) }},
	{ColumnInfo{"provider.substitutability", "Sostituibilità", "Fornitore", ""}, func(r registerRow) string { return r.p.SubstName }},
	{ColumnInfo{"provider.critical", "Fornitore critico (calcolato)", "Fornitore", ""}, func(r registerRow) string { return yesNo(r.p.Critical) }},
	{ColumnInfo{"provider.critical_reason", "Motivo della criticità", "Fornitore", ""}, func(r registerRow) string { return r.p.CriticalReason }},
	{ColumnInfo{"provider.stage", "Stato del fornitore", "Fornitore", ""}, func(r registerRow) string { return r.p.Phase }},
	{ColumnInfo{"subcontracting.names", "Subappaltatori", "Catena di subfornitura", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string {
			var out []string
			for _, s := range c.Subcontractors {
				x := s.Name
				if s.Country != "" {
					x += " (" + s.Country + ")"
				}
				out = append(out, x)
			}
			return strings.Join(out, "; ")
		})
	}},
	{ColumnInfo{"subcontracting.services", "Servizi subappaltati", "Catena di subfornitura", ""}, func(r registerRow) string {
		return cv(r.c, func(c *Contract) string {
			var out []string
			for _, s := range c.Subcontractors {
				if s.Service != "" {
					out = append(out, s.Name+": "+s.Service)
				}
			}
			return strings.Join(out, "; ")
		})
	}},
}

var columnCatalog = func() map[string]colDef {
	m := map[string]colDef{}
	for _, c := range columnList {
		m[c.Key] = c
	}
	return m
}()

// ColumnCatalog elenca le colonne disponibili, nell'ordine del catalogo.
func ColumnCatalog() []ColumnInfo {
	out := make([]ColumnInfo, len(columnList))
	for i, c := range columnList {
		out[i] = c.ColumnInfo
	}
	return out
}

func defaultColumns() []Column {
	keys := []string{"contract.reference", "provider.name", "provider.lei", "provider.country", "provider.intragroup", "contract.service_type",
		"contract.services", "functions.description", "functions.critical", "applications.names", "contract.start", "contract.end",
		"contract.notice_days", "contract.data_locations", "contract.processing_locations", "subcontracting.names",
		"provider.substitutability", "contract.exit_strategy", "provider.critical"}
	out := make([]Column, len(keys))
	for i, k := range keys {
		out[i] = Column{Key: k, Label: columnCatalog[k].Label}
	}
	return out
}

// Grani del registro: le righe del CSV.
var registerGrains = []string{"contract", "provider", "entity", "entity_contract"}

// RegisterExport scrive il registro delle informazioni in CSV. Le righe (grain):
//   - "contract" (predefinito): una per contratto; i fornitori senza contratti compaiono con le
//     colonne del contratto vuote; le colonne dell'entità elencano le entità che lo usano;
//   - "provider": una per fornitore (con il primo contratto, per scadenza);
//   - "entity": una per entità del registro (l'elenco delle entità nel perimetro);
//   - "entity_contract": una per entità e contratto che usa (chi usa quali servizi ICT); le
//     entità che non usano contratti compaiono con le colonne del contratto vuote.
//
// columns vuoto = quelle configurate.
func (s *Service) RegisterExport(ctx context.Context, tx pgx.Tx, actor engine.Actor, w io.Writer, keys []string, grain string) error {
	if err := requireType(actor, ProviderType); err != nil {
		return err
	}
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return err
	}
	cols := st.RegisterColumns
	if len(keys) > 0 {
		in := make([]Column, 0, len(keys))
		for _, k := range keys {
			in = append(in, Column{Key: strings.TrimSpace(k)})
		}
		if cols, err = validColumns(in); err != nil {
			return err
		}
	}
	if grain != "" && !slices.Contains(registerGrains, grain) {
		return engine.InvalidCode("validation.risk.grain", "grain", "righe per contratto (contract), fornitore (provider), entità (entity) o entità e contratto (entity_contract)")
	}
	d, err := s.loadRegisterData(ctx, tx, actor)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	head := make([]string, len(cols))
	for i, c := range cols {
		head[i] = c.Label
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	write := func(r registerRow) error {
		r.holder, r.byID = d.holder, d.byID
		rec := make([]string, len(cols))
		for i, c := range cols {
			rec[i] = columnCatalog[c.Key].value(r)
		}
		return cw.Write(rec)
	}
	if grain == "entity" || grain == "entity_contract" {
		if err := d.writeEntityRows(write, grain); err != nil {
			return err
		}
		d.providers = nil
	}
	if err := d.writeProviderRows(write, grain); err != nil {
		return err
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	return auditedValue(ctx, tx, actor, "ict_register.export", "ict_register", "", registerExported{len(cols), len(d.providerByID), len(d.entities), grain})
}

// notifyContract avvisa il referente del fornitore e il gruppo Risk management.
func (s *Service) notifyContract(ctx context.Context, tx pgx.Tx, c Contract) error {
	members, groups, err := roleHolders(ctx, tx, c.ProviderID, RoleProviderOwner)
	if err != nil {
		return err
	}
	gid, err := risksql.New(tx).GroupIDByName(ctx, GroupRisk)
	if err == nil {
		groups = append(groups, gid)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: c.ProviderID, Members: members, Groups: groups},
		contractExpiring{Event: "contract_expiring", Contract: c.Reference, Provider: c.Provider, EndDate: sqlval.Deref(c.EndDate)})
	return err
}

// contractWrite raccoglie i valori già controllati che UpdateContract scrive.
type contractWrite struct {
	start, end, tested *time.Time
	clear              []string
	dl, pl             []string
	subs               []byte
}

// contractClear elenca i campi da svuotare e controlla preavviso, costo e valuta indicati.
func contractClear(in *ContractInput) ([]string, error) {
	clear := []string{}
	for _, name := range in.Clear {
		if (name != "notice_days" && name != "annual_cost_cents") || (name == "notice_days" && in.NoticeDays != nil) || (name == "annual_cost_cents" && in.AnnualCostCents != nil) {
			return nil, engine.InvalidValue("clear", "si svuotano solo preavviso e costo annuo (notice_days, annual_cost_cents), e non insieme a un valore nuovo")
		}
		clear = append(clear, name)
	}
	if in.NoticeDays != nil && (*in.NoticeDays < 0 || *in.NoticeDays > 1095) {
		return nil, engine.OutOfRange("notice_days", 0, 1095, "preavviso di disdetta tra 0 e 1095 giorni")
	}
	if in.AnnualCostCents != nil && *in.AnnualCostCents < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "annual_cost_cents", "il costo non può essere negativo")
	}
	if in.Currency != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.Currency))
		if c != "" && !regexp.MustCompile(`^[A-Z]{3}$`).MatchString(c) {
			return nil, engine.InvalidCode("validation.risk.currency_code", "currency", "valuta: codice ISO di tre lettere (es. EUR)")
		}
		in.Currency = &c
	}
	return clear, nil
}

// prepareContractWrite normalizza e valida l'input del contratto, nell'ordine dei campi.
func prepareContractWrite(in *ContractInput) (*contractWrite, error) {
	if in.Criticality != nil {
		c, ok := normCriticality(*in.Criticality)
		if !ok {
			return nil, engine.InvalidValue("criticality", "criticità non ammessa (bassa, media, alta, critica)")
		}
		in.Criticality = &c
	}
	start, err := parseDate("start_date", sqlval.Deref(in.StartDate))
	if err != nil {
		return nil, err
	}
	end, err := parseDate("end_date", sqlval.Deref(in.EndDate))
	if err != nil {
		return nil, err
	}
	tested, err := parseDate("exit_tested_on", sqlval.Deref(in.ExitTestedOn))
	if err != nil {
		return nil, err
	}
	clear, err := contractClear(in)
	if err != nil {
		return nil, err
	}
	dl, err := countries("data_locations", in.DataLocations)
	if err != nil {
		return nil, err
	}
	pl, err := countries("processing_locations", in.ProcessingLocations)
	if err != nil {
		return nil, err
	}
	subs, err := normalizeSubcontractors(in.Subcontractors)
	if err != nil {
		return nil, err
	}
	for f, v := range map[string]*string{"service_type": in.ServiceType, "services": in.Services, "functions": in.Functions, "exit_strategy": in.ExitStrategy} {
		if v != nil && len(*v) > 10000 {
			return nil, engine.InvalidCode("validation.risk.text_too_long", f, "testo troppo lungo")
		}
	}
	return &contractWrite{start: start, end: end, tested: tested, clear: clear, dl: dl, pl: pl, subs: subs}, nil
}

// normalizeSubcontractors ripulisce l'elenco dei subappaltatori e lo serializza (nil se non indicato).
func normalizeSubcontractors(input *[]Subcontractor) ([]byte, error) {
	var subs []byte
	if input != nil {
		list := []Subcontractor{}
		for _, sc := range *input {
			sc.Name, sc.Country, sc.Service, sc.LEI = strings.TrimSpace(sc.Name), strings.ToUpper(strings.TrimSpace(sc.Country)), strings.TrimSpace(sc.Service), strings.ToUpper(strings.TrimSpace(sc.LEI))
			if sc.Name == "" {
				continue
			}
			if sc.Country != "" && !countryRe.MatchString(sc.Country) {
				return nil, engine.InvalidValue("subcontractors", "subappaltatore %s: paese non valido", sc.Name)
			}
			if sc.LEI != "" && !leiRe.MatchString(sc.LEI) {
				return nil, engine.InvalidValue("subcontractors", "subappaltatore %s: LEI non valido", sc.Name)
			}
			list = append(list, sc)
		}
		if len(list) > 50 {
			return nil, engine.InvalidCode("validation.risk.subcontractors_too_many", "subcontractors", "al massimo 50 subappaltatori")
		}
		subs, _ = json.Marshal(list)
	}
	return subs, nil
}

// openContract crea il contratto (id vuoto) o lo blocca per modificarlo; restituisce id e fornitore.
func (s *Service) openContract(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, id string, in ContractInput) (string, string, error) {
	var providerID string
	if id == "" {
		p, err := s.resolveTyped(ctx, tx, actor, providerRef, ProviderType)
		if err != nil {
			return "", "", err
		}
		providerID = p.ID
		if in.Reference == nil || strings.TrimSpace(*in.Reference) == "" {
			return "", "", engine.Required("reference", "il riferimento del contratto è obbligatorio")
		}
		id = db.NewID()
		if err := risksql.New(tx).InsertContract(ctx, risksql.InsertContractParams{ID: id, ProviderElementID: providerID, Reference: strings.TrimSpace(*in.Reference),
			CreatedBy: optionalTrim(actor.MemberID)}); err != nil {
			if strings.Contains(err.Error(), "ict_contracts_reference_uq") {
				return "", "", engine.Duplicate("reference", "c'è già un contratto con questo riferimento")
			}
			return "", "", err
		}
	} else {
		var err error
		if providerID, err = risksql.New(tx).LockContract(ctx, id); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", "", engine.ErrNotFound
			}
			return "", "", err
		}
	}
	return id, providerID, nil
}

// saveContractLinks riscrive le applicazioni coperte e le entità del contratto, se indicate.
func (s *Service) saveContractLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, providerID string, in ContractInput) error {
	if in.Applications != nil {
		if err := risksql.New(tx).ClearContractApplications(ctx, id); err != nil {
			return err
		}
		for _, a := range *in.Applications {
			app, err := s.resolveTyped(ctx, tx, actor, a, AppType)
			if errors.Is(err, engine.ErrNotFound) {
				return engine.NotFound("applications", "application", "applicazione %q inesistente", a)
			}
			if err != nil {
				return err
			}
			if err := risksql.New(tx).AddContractApplication(ctx, risksql.AddContractApplicationParams{ContractID: id, ApplicationID: app.ID}); err != nil {
				return err
			}
			// L'applicazione del contratto dipende dal fornitore anche nel grafo.
			if _, err := relate(ctx, tx, actor, RelProvidedBy, app.ID, providerID); err != nil {
				return err
			}
		}
	}
	if in.Entities != nil {
		if err := s.setContractEntities(ctx, tx, id, *in.Entities); err != nil {
			return err
		}
	}
	return nil
}

// registerData raccoglie ciò che serve a scrivere il registro: fornitori, contratti ed entità con i loro indici.
type registerData struct {
	providers    []Provider
	entities     []Entity
	byProvider   map[string][]*Contract
	contractByID map[string]*Contract
	providerByID map[string]Provider
	byID         map[string]*Entity
	holder       *Entity
}

// loadRegisterData legge fornitori, contratti ed entità visibili all'attore, in questo ordine.
func (s *Service) loadRegisterData(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*registerData, error) {
	providers, err := s.Providers(ctx, tx, actor, "", false)
	if err != nil {
		return nil, err
	}
	contracts, err := s.Contracts(ctx, tx, actor, "", false)
	if err != nil {
		return nil, err
	}
	byProvider := map[string][]*Contract{}
	contractByID := map[string]*Contract{}
	for i := range contracts {
		byProvider[contracts[i].ProviderID] = append(byProvider[contracts[i].ProviderID], &contracts[i])
		contractByID[contracts[i].ID] = &contracts[i]
	}
	providerByID := map[string]Provider{}
	for _, p := range providers {
		providerByID[p.ID] = p
	}
	entities, err := s.Entities(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	byID := map[string]*Entity{}
	var holder *Entity
	for i := range entities {
		byID[entities[i].ID] = &entities[i]
		if entities[i].RegisterHolder {
			holder = &entities[i]
		}
	}
	return &registerData{providers: providers, entities: entities, byProvider: byProvider, contractByID: contractByID,
		providerByID: providerByID, byID: byID, holder: holder}, nil
}

// writeEntityRows scrive una riga per entità, o per entità e contratto.
func (d *registerData) writeEntityRows(write func(registerRow) error, grain string) error {
	for i := range d.entities {
		e := &d.entities[i]
		if grain == "entity" || len(e.Contracts) == 0 {
			if err := write(registerRow{e: e}); err != nil {
				return err
			}
			continue
		}
		for _, ec := range e.Contracts {
			if c := d.contractByID[ec.ID]; c != nil {
				if err := write(registerRow{p: d.providerByID[c.ProviderID], c: c, e: e}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// writeProviderRows scrive le righe per fornitore o per contratto.
func (d *registerData) writeProviderRows(write func(registerRow) error, grain string) error {
	for _, p := range d.providers {
		cs := d.byProvider[p.ID]
		if grain == "provider" || len(cs) == 0 {
			var c *Contract
			if len(cs) > 0 {
				c = cs[0] // per fornitore: il primo contratto (per scadenza)
			}
			if err := write(registerRow{p: p, c: c}); err != nil {
				return err
			}
			continue
		}
		for _, c := range cs {
			if err := write(registerRow{p: p, c: c}); err != nil {
				return err
			}
		}
	}
	return nil
}
