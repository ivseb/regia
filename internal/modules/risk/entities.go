package risk

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Entità del registro delle informazioni DORA (migrazione 0154): l'entità che tiene il registro e
// le entità finanziarie del gruppo nel perimetro, con LEI, paese, tipo, autorità competente, date
// di inclusione ed esclusione ed entità madre; e quali entità usano ciascun accordo contrattuale
// con i fornitori ICT. Le entità non sono elementi: sono anagrafica del modulo, come i contratti.
// Leggono tutti (element.read), modifica chi amministra il rischio ICT (risk.admin).

// Entity è un'entità del registro.
type Entity struct {
	ID                 string  `json:"id"`
	LEI                string  `json:"lei"`
	Name               string  `json:"name"`
	Country            *string `json:"country"`
	EntityType         string  `json:"entity_type"`
	CompetentAuthority string  `json:"competent_authority"`
	RegisterHolder     bool    `json:"is_register_holder"`
	ParentLEI          *string `json:"parent_lei"`
	ParentName         string  `json:"parent_name"`
	IncludedOn         *string `json:"included_on"`
	ExcludedOn         *string `json:"excluded_on"`
	Notes              string  `json:"notes"`
	// InScope: inclusa e non ancora esclusa alla data di oggi.
	InScope bool `json:"in_scope"`
	// Contracts: gli accordi contrattuali che l'entità usa.
	Contracts []EntityContract `json:"contracts"`
}

// EntityContract è un accordo usato da un'entità.
type EntityContract struct {
	ID          string `json:"id"`
	Reference   string `json:"reference"`
	ProviderKey string `json:"provider_key"`
	Provider    string `json:"provider"`
}

// EntityRef è un'entità come compare nel contratto.
type EntityRef struct {
	ID   string `json:"id"`
	LEI  string `json:"lei"`
	Name string `json:"name"`
}

// EntityTypes sono i tipi di entità finanziaria proposti nell'interfaccia (categorie dell'art. 2,
// par. 1, del Reg. (UE) 2022/2554, riassunte da noi: da verificare). Il campo resta libero.
var EntityTypes = []string{
	"ente creditizio", "istituto di pagamento", "istituto di moneta elettronica", "impresa di investimento",
	"fornitore di servizi per le cripto-attività", "depositario centrale di titoli", "controparte centrale",
	"sede di negoziazione", "repertorio di dati sulle negoziazioni", "gestore di fondi di investimento alternativi",
	"società di gestione (OICVM)", "fornitore di servizi di comunicazione dati", "impresa di assicurazione",
	"impresa di riassicurazione", "intermediario assicurativo", "ente pensionistico aziendale o professionale",
	"agenzia di rating del credito", "amministratore di indici di riferimento critici",
	"fornitore di servizi di crowdfunding", "repertorio di dati sulle cartolarizzazioni",
}

// EntityInput crea o modifica un'entità. Nella modifica solo i campi valorizzati cambiano.
type EntityInput struct {
	LEI                *string `json:"lei"`
	Name               *string `json:"name"`
	Country            *string `json:"country"`
	EntityType         *string `json:"entity_type"`
	CompetentAuthority *string `json:"competent_authority"`
	RegisterHolder     *bool   `json:"is_register_holder"`
	ParentLEI          *string `json:"parent_lei"`
	ParentName         *string `json:"parent_name"`
	IncludedOn         *string `json:"included_on"`
	ExcludedOn         *string `json:"excluded_on"`
	Notes              *string `json:"notes"`
}

// normLEI controlla il formato del codice LEI come per i fornitori (providers.go).
func normLEI(field string, p *string) error {
	if p == nil {
		return nil
	}
	v := strings.ToUpper(strings.TrimSpace(*p))
	if v != "" && !leiRe.MatchString(v) {
		return engine.InvalidValue(field, "codice LEI non valido (20 caratteri: lettere maiuscole e cifre)")
	}
	*p = v
	return nil
}

func (in *EntityInput) validate(create bool) error {
	if err := normLEI("lei", in.LEI); err != nil {
		return err
	}
	if err := normLEI("parent_lei", in.ParentLEI); err != nil {
		return err
	}
	if create && (in.LEI == nil || *in.LEI == "") {
		return engine.Required("lei", "il codice LEI dell'entità è obbligatorio")
	}
	if in.LEI != nil && *in.LEI == "" {
		return engine.Required("lei", "il codice LEI dell'entità è obbligatorio")
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
	}
	if (create && (in.Name == nil || *in.Name == "")) || (in.Name != nil && *in.Name == "") {
		return engine.Required("name", "il nome dell'entità è obbligatorio")
	}
	if in.Country != nil {
		v := strings.ToUpper(strings.TrimSpace(*in.Country))
		if v != "" && !countryRe.MatchString(v) {
			return engine.InvalidCode("validation.risk.country_code", "country", "paese: codice ISO di due lettere (es. IT)")
		}
		in.Country = &v
	}
	for f, p := range map[string]*string{"name": in.Name, "entity_type": in.EntityType, "competent_authority": in.CompetentAuthority, "parent_name": in.ParentName} {
		if p != nil {
			*p = strings.TrimSpace(*p)
			if len(*p) > 300 {
				return engine.TooLong(f, 300, "testo troppo lungo (massimo 300 caratteri)")
			}
		}
	}
	if in.Notes != nil {
		*in.Notes = strings.TrimSpace(*in.Notes)
		if len(*in.Notes) > 5000 {
			return engine.TooLong("notes", 5000, "testo troppo lungo (massimo 5000 caratteri)")
		}
	}
	return nil
}

const selectEntity = `select id::text, lei, name, country, entity_type, competent_authority, is_register_holder, parent_lei, parent_name,
	included_on, excluded_on, notes from ict_entities`

func (s *Service) scanEntities(ctx context.Context, tx pgx.Tx, rows pgx.Rows) ([]Entity, error) {
	out := []Entity{}
	today := s.today()
	for rows.Next() {
		var e Entity
		var inc, exc *time.Time
		if err := rows.Scan(&e.ID, &e.LEI, &e.Name, &e.Country, &e.EntityType, &e.CompetentAuthority, &e.RegisterHolder, &e.ParentLEI,
			&e.ParentName, &inc, &exc, &e.Notes); err != nil {
			rows.Close()
			return nil, err
		}
		e.IncludedOn, e.ExcludedOn = dateStr(inc), dateStr(exc)
		e.InScope = (inc == nil || !inc.After(today)) && (exc == nil || exc.After(today))
		e.Contracts = []EntityContract{}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Il nome della madre, se è un'entità del registro e non è stato scritto a mano.
	byLEI := map[string]string{}
	nr, err := tx.Query(ctx, `select lei, name from ict_entities`)
	if err != nil {
		return nil, err
	}
	for nr.Next() {
		var lei, name string
		if err := nr.Scan(&lei, &name); err != nil {
			nr.Close()
			return nil, err
		}
		byLEI[lei] = name
	}
	nr.Close()
	if err := nr.Err(); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i := range out {
		idx[out[i].ID] = i
		if out[i].ParentName == "" && out[i].ParentLEI != nil {
			out[i].ParentName = byLEI[*out[i].ParentLEI]
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(out))
	for _, e := range out {
		ids = append(ids, e.ID)
	}
	r, err := tx.Query(ctx, `select ce.entity_id::text, c.id::text, c.reference, e.ref, e.title
		from ict_contract_entities ce
		join ict_contracts c on c.tenant_id = ce.tenant_id and c.id = ce.contract_id
		join elements e on e.tenant_id = c.tenant_id and e.id = c.provider_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		where ce.entity_id::text = any($1) order by c.reference`, ids)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for r.Next() {
		var eid string
		var c EntityContract
		if err := r.Scan(&eid, &c.ID, &c.Reference, &c.ProviderKey, &c.Provider); err != nil {
			return nil, err
		}
		if i, ok := idx[eid]; ok {
			out[i].Contracts = append(out[i].Contracts, c)
		}
	}
	return out, r.Err()
}

// Entities elenca le entità del registro (provider.read): prima chi tiene il registro, poi per nome.
func (s *Service) Entities(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Entity, error) {
	if err := requireType(actor, ProviderType); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, selectEntity+` order by is_register_holder desc, lower(name), lei`)
	if err != nil {
		return nil, err
	}
	return s.scanEntities(ctx, tx, rows)
}

func (s *Service) entity(ctx context.Context, tx pgx.Tx, id string) (*Entity, error) {
	rows, err := tx.Query(ctx, selectEntity+` where id::text = $1 or lei = upper($1)`, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	list, err := s.scanEntities(ctx, tx, rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// RegisterHolder restituisce l'entità che tiene il registro (nil se non è indicata).
func (s *Service) RegisterHolder(ctx context.Context, tx pgx.Tx) (*Entity, error) {
	rows, err := tx.Query(ctx, selectEntity+` where is_register_holder`)
	if err != nil {
		return nil, err
	}
	list, err := s.scanEntities(ctx, tx, rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// SaveEntity crea (id vuoto) o modifica un'entità (risk.admin). Indicare un'altra entità come
// quella che tiene il registro toglie il segno alla precedente.
func (s *Service) SaveEntity(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in EntityInput) (*Entity, error) {
	if err := requireAdmin(actor); err != nil {
		return nil, err
	}
	if err := in.validate(id == ""); err != nil {
		return nil, err
	}
	inc, err := parseDate("included_on", sqlval.Deref(in.IncludedOn))
	if err != nil {
		return nil, err
	}
	exc, err := parseDate("excluded_on", sqlval.Deref(in.ExcludedOn))
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = db.NewID()
		if _, err := tx.Exec(ctx, `insert into ict_entities (tenant_id, id, lei, name, created_by) values (app_tenant(), $1, $2, $3, $4)`,
			id, *in.LEI, *in.Name, sqlval.NullableTrim(actor.MemberID)); err != nil {
			if strings.Contains(err.Error(), "ict_entities_lei_uq") {
				return nil, engine.Duplicate("lei", "c'è già un'entità con questo LEI")
			}
			return nil, err
		}
	} else {
		cur, err := s.entity(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		id = cur.ID
	}
	if in.RegisterHolder != nil && *in.RegisterHolder {
		if _, err := tx.Exec(ctx, `update ict_entities set is_register_holder = false, updated_at = now() where is_register_holder and id <> $1`, id); err != nil {
			return nil, err
		}
	}
	_, err = tx.Exec(ctx, `update ict_entities set
		lei = coalesce(nullif($2, ''), lei), name = coalesce(nullif($3, ''), name),
		country = case when $4::text is null then country else nullif($4, '') end,
		entity_type = coalesce($5, entity_type), competent_authority = coalesce($6, competent_authority),
		is_register_holder = coalesce($7, is_register_holder),
		parent_lei = case when $8::text is null then parent_lei else nullif($8, '') end,
		parent_name = coalesce($9, parent_name),
		included_on = case when $13 then $10::date else included_on end,
		excluded_on = case when $14 then $11::date else excluded_on end,
		notes = coalesce($12, notes), updated_at = now()
		where id = $1`, id, sqlval.Deref(in.LEI), sqlval.Deref(in.Name), in.Country, in.EntityType, in.CompetentAuthority, in.RegisterHolder,
		in.ParentLEI, in.ParentName, inc, exc, in.Notes, in.IncludedOn != nil, in.ExcludedOn != nil)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "ict_entities_dates"):
			return nil, engine.InvalidCode("validation.risk.entity_excluded_before_included", "excluded_on", "l'esclusione è prima dell'inclusione")
		case strings.Contains(err.Error(), "ict_entities_lei_uq"):
			return nil, engine.Duplicate("lei", "c'è già un'entità con questo LEI")
		}
		return nil, err
	}
	var lei, parent string
	if err := tx.QueryRow(ctx, `select lei, coalesce(parent_lei, '') from ict_entities where id = $1`, id).Scan(&lei, &parent); err != nil {
		return nil, err
	}
	if lei == parent {
		return nil, engine.InvalidCode("validation.risk.entity_parent_self", "parent_lei", "un'entità non può essere madre di sé stessa")
	}
	if err := audited(ctx, tx, actor, "ict_entity.save", "ict_entity", id, map[string]any{"lei": lei}); err != nil {
		return nil, err
	}
	return s.entity(ctx, tx, id)
}

// DeleteEntity cancella un'entità (risk.admin) e i suoi collegamenti ai contratti. Un'entità uscita
// dal perimetro di solito non si cancella: si registra la data di esclusione.
func (s *Service) DeleteEntity(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireAdmin(actor); err != nil {
		return err
	}
	var eid, lei string
	err := tx.QueryRow(ctx, `delete from ict_entities where id::text = $1 or lei = upper($1) returning id::text, lei`, strings.TrimSpace(id)).Scan(&eid, &lei)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return audited(ctx, tx, actor, "ict_entity.delete", "ict_entity", eid, map[string]any{"lei": lei})
}

// setContractEntities sostituisce le entità che usano un contratto (per id o per LEI).
func (s *Service) setContractEntities(ctx context.Context, tx pgx.Tx, contractID string, refs []string) error {
	if _, err := tx.Exec(ctx, "delete from ict_contract_entities where contract_id = $1", contractID); err != nil {
		return err
	}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		e, err := s.entity(ctx, tx, ref)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("entities", "", "entità %q inesistente", ref)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into ict_contract_entities (tenant_id, contract_id, entity_id) values (app_tenant(), $1, $2)
			on conflict do nothing`, contractID, e.ID); err != nil {
			return err
		}
	}
	return nil
}

// contractEntities legge le entità di un contratto.
func contractEntities(ctx context.Context, tx pgx.Tx, contractID string) ([]EntityRef, error) {
	rows, err := tx.Query(ctx, `select en.id::text, en.lei, en.name from ict_contract_entities ce
		join ict_entities en on en.tenant_id = ce.tenant_id and en.id = ce.entity_id
		where ce.contract_id = $1 order by en.is_register_holder desc, lower(en.name)`, contractID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EntityRef{}
	for rows.Next() {
		var e EntityRef
		if err := rows.Scan(&e.ID, &e.LEI, &e.Name); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
