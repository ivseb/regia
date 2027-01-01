package providers

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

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
	Applications       []core.Ref      `json:"applications"`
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

// SelectContract e scanContracts servono ancora a deadlines.go, che aggiunge il proprio filtro al testo: le
// righe finiscono nello stesso percorso delle query tipizzate (completeContracts).
const SelectContract = `
	select c.id::text, c.provider_element_id::text, e.ref, e.title, c.reference, c.service_type, c.services, c.functions,
	       c.supports_critical_function, c.criticality, c.start_date, c.end_date, c.notice_days, c.annual_cost_cents, c.currency::text,
	       c.data_locations, c.processing_locations, c.subcontractors, c.exit_strategy, c.exit_tested_on, c.governing_law, c.auto_renewal,
	       c.rto_minutes, c.rpo_minutes
	from ict_contracts c
	join elements e on e.tenant_id = c.tenant_id and e.id = c.provider_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id`

// ScanContracts legge i contratti da una query e segna quelli in scadenza entro il preavviso.
func (s *Service) ScanContracts(ctx context.Context, tx pgx.Tx, rows pgx.Rows, noticeDays int) ([]Contract, error) {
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
		if out[i].Applications, err = core.Refs(apps, err); err != nil {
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
		StartDate: core.DateStr(r.StartDate), EndDate: core.DateStr(r.EndDate), NoticeDays: core.ConvertPtr[int32, int](r.NoticeDays), AnnualCostCents: r.AnnualCostCents,
		Currency: r.Currency, DataLocations: r.DataLocations, ProcessingLocation: r.ProcessingLocations, ExitStrategy: r.ExitStrategy,
		ExitTestedOn: core.DateStr(r.ExitTestedOn), GoverningLaw: r.GoverningLaw, AutoRenewal: r.AutoRenewal,
		RTOMinutes: core.ConvertPtr[int32, int](r.RtoMinutes), RPOMinutes: core.ConvertPtr[int32, int](r.RpoMinutes)}
	if c.Criticality != nil {
		c.CriticalityName = CritNames[*c.Criticality]
	}
	if err := json.Unmarshal(r.Subcontractors, &c.Subcontractors); err != nil {
		return c, err
	}
	if r.EndDate != nil {
		d := int(r.EndDate.Sub(s.Today()).Hours() / 24)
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

// UnmarshalJSON segna il campo come presente anche quando il valore è null: così un aggiornamento distingue
// «campo assente, non toccare» da «campo presente a null, azzera».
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
	start, err := core.ParseDate("start_date", sqlval.Deref(in.StartDate))
	if err != nil {
		return nil, err
	}
	end, err := core.ParseDate("end_date", sqlval.Deref(in.EndDate))
	if err != nil {
		return nil, err
	}
	tested, err := core.ParseDate("exit_tested_on", sqlval.Deref(in.ExitTestedOn))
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
		p, err := s.ResolveTyped(ctx, tx, actor, providerRef, core.ProviderType)
		if err != nil {
			return "", "", err
		}
		providerID = p.ID
		if in.Reference == nil || strings.TrimSpace(*in.Reference) == "" {
			return "", "", engine.Required("reference", "il riferimento del contratto è obbligatorio")
		}
		id = db.NewID()
		if err := risksql.New(tx).InsertContract(ctx, risksql.InsertContractParams{ID: id, ProviderElementID: providerID, Reference: strings.TrimSpace(*in.Reference),
			CreatedBy: core.OptionalTrim(actor.MemberID)}); err != nil {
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
			app, err := s.ResolveTyped(ctx, tx, actor, a, core.AppType)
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
			if _, err := core.Relate(ctx, tx, actor, core.RelProvidedBy, app.ID, providerID); err != nil {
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

// SaveContract crea (id vuoto) o modifica un contratto del fornitore (risk.admin).
func (s *Service) SaveContract(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerRef, id string, in ContractInput) (*Contract, error) {
	if err := core.RequireAdmin(actor); err != nil {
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
		NoticeDays: core.ConvertPtr[int, int32](in.NoticeDays), AnnualCostCents: in.AnnualCostCents, Currency: in.Currency,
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
	if err := core.AuditedValue(ctx, tx, actor, "ict_contract.save", "ict_contract", id, contractProvider{Provider: providerID}); err != nil {
		return nil, err
	}
	return s.contract(ctx, tx, id)
}

func (s *Service) contract(ctx context.Context, tx pgx.Tx, id string) (*Contract, error) {
	st, err := LoadSettings(ctx, tx)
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
	if err := core.RequireAdmin(actor); err != nil {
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
	return core.AuditedValue(ctx, tx, actor, "ict_contract.delete", "ict_contract", id, contractDeleted{contractProvider{Provider: gone.ProviderID}, contractRef{Reference: gone.Reference}})
}

// Contracts elenca i contratti (provider.read); expiring = solo quelli in scadenza o scaduti. Chi non legge i
// fornitori vede i contratti del solo fornitore indicato, se lo può aprire (ne è il referente).
func (s *Service) Contracts(ctx context.Context, tx pgx.Tx, actor engine.Actor, providerID string, expiring bool) ([]Contract, error) {
	if err := core.RequireRead(actor); err != nil {
		return nil, err
	}
	if !core.SeesAll(actor, core.ProviderType) {
		if providerID == "" {
			return nil, engine.ErrForbidden
		}
		if ok, err := s.Eng.CanRead(ctx, tx, actor, providerID); err != nil || !ok {
			return nil, errors.Join(err, engine.ErrForbidden)
		}
	}
	st, err := LoadSettings(ctx, tx)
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
