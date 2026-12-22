package providers

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/platform/sqlval"
)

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

func appNames(c *Contract, f func(core.Ref) string) string {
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
	{ColumnInfo{"applications.names", "Applicazioni servite", "Funzioni", ""}, func(r registerRow) string { return appNames(r.c, func(a core.Ref) string { return a.Title }) }},
	{ColumnInfo{"applications.keys", "Chiavi delle applicazioni", "Funzioni", ""}, func(r registerRow) string { return appNames(r.c, func(a core.Ref) string { return a.Key }) }},
	{ColumnInfo{"applications.critical", "Applicazioni con funzione critica", "Funzioni", ""}, func(r registerRow) string {
		return appNames(r.c, func(a core.Ref) string {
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
	if err := core.RequireType(actor, core.ProviderType); err != nil {
		return err
	}
	st, err := LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	cols := st.RegisterColumns
	if len(keys) > 0 {
		in := make([]Column, 0, len(keys))
		for _, k := range keys {
			in = append(in, Column{Key: strings.TrimSpace(k)})
		}
		if cols, err = ValidColumns(in); err != nil {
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
	return core.AuditedValue(ctx, tx, actor, "ict_register.export", "ict_register", "", registerExported{len(cols), len(d.providerByID), len(d.entities), grain})
}
