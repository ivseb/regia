package report

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Portale del richiedente (demand.md §14 D01, §16 decisione 7). Il richiedente ha
// portal.submit e vede solo le proprie richieste (engine.CanRead: segnalatore o
// stakeholder). Il portale è configurabile per tenant: benvenuto, tipi esposti con i
// campi mostrati, spiegazione delle fasi in parole semplici.

// StandardFields sono i dati della domanda che il portale può chiedere al richiedente.
var StandardFields = []struct{ Key, Label string }{
	{"requesting_unit_id", "Unità richiedente"},
	{"driver", "Motivazione principale"},
	{"is_mandatory", "Obbligo normativo"},
	{"regulatory_deadline", "Scadenza normativa"},
	{"desired_date", "Data desiderata di go-live"},
}

func standardKnown(k string) bool {
	for _, f := range StandardFields {
		if f.Key == k {
			return true
		}
	}
	return false
}

// PortalType è un tipo di richiesta esposto nel portale.
type PortalType struct {
	Type        string   `json:"type"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Fields      []string `json:"fields"`   // campi personalizzati mostrati, nell'ordine
	Standard    []string `json:"standard"` // dati della domanda mostrati
}

type PortalSettings struct {
	Welcome    string            `json:"welcome"`
	Types      []PortalType      `json:"types"`
	PhaseTexts map[string]string `json:"phase_texts"`
	// Solo in lettura: tipi che si possono esporre, campi standard, fasi del processo.
	Available []AvailableType `json:"available,omitempty"`
	Standard  []NamedField    `json:"standard_fields,omitempty"`
	Phases    []PhaseText     `json:"phases,omitempty"`
	UpdatedAt *time.Time      `json:"updated_at"`
	CanEdit   bool            `json:"can_edit"`
}

type AvailableType struct {
	Key    string       `json:"key"`
	Name   string       `json:"name"`
	Fields []NamedField `json:"fields"`
}

type NamedField struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type PhaseText struct {
	Name        string `json:"name"`
	Description string `json:"description"` // del processo
	Default     string `json:"default"`     // testo semplice di prodotto
}

// afterApproval apre il testo delle fasi che seguono l'approvazione.
const afterApproval = "È approvata: "

// draftReadOnly: il testo della bozza per chi la legge senza averla aperta (N9).
const draftReadOnly = "La richiesta è ancora una bozza: la completa e la invia chi l'ha aperta."

// defaultPhaseTexts spiegano le fasi del processo standard in parole semplici.
var defaultPhaseTexts = map[string]string{
	"Bozza":            "La richiesta è ancora una bozza: puoi modificarla e inviarla quando è pronta.",
	"Inviata":          "L'abbiamo ricevuta. Il demand management la prenderà in carico a breve.",
	"Triage":           "Stiamo controllando che sia completa e che non ci siano già richieste simili.",
	"Valutazione":      "Stiamo stimando costi, benefici e rischi. Se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Prioritizzazione": "La stiamo confrontando con le altre richieste per decidere le priorità.",
	"Approvazione":     "È in attesa della decisione dello sponsor e degli organi previsti.",
	"Pianificazione":   afterApproval + "stiamo organizzando team, budget e date.",
	"In esecuzione":    "I team ci stanno lavorando.",
	"Chiusa":           "È stata completata e chiusa.",
	"Sospesa":          "È ferma in attesa di una decisione o di una risorsa. Ti avviseremo quando riparte.",
	"Da ridecidere":    "Chi lavora al progetto ha detto che così non si può fare. Qui sotto trovi il motivo e le alternative: scegli come andare avanti.",
	"Respinta":         "Non è stata approvata.",
	"Ritirata":         "È stata ritirata.",
	// Modello «Demand snello, valutazioni nel progetto».
	"Stima di massima": "Stiamo stimando a grandi linee tempi, costi e sistemi coinvolti. Se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
}

func canPortal(a engine.Actor) bool { return a.Has(rbac.PortalSubmit) || a.Has(rbac.ElementWrite) }

// canConfigurePortal: impostazioni e catalogo del portale per intero (portfolio.admin o
// responsabile di tutta l'area del portale).
func canConfigurePortal(ctx context.Context, tx pgx.Tx, a engine.Actor) (bool, error) {
	return engine.CanConfigure(ctx, tx, a, engine.AreaPortal, "", "")
}

// requirePortal e requirePortalEntry: errore di accesso se non può.
func requirePortal(ctx context.Context, tx pgx.Tx, a engine.Actor) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaPortal, "", "")
}

func requirePortalEntry(ctx context.Context, tx pgx.Tx, a engine.Actor, key string) error {
	return engine.RequireConfigure(ctx, tx, a, engine.AreaPortal, engine.KindPortalEntry, key)
}

// typeFieldKeys sono i campi personalizzati del tipo, nell'ordine.
func (s *Service) typeFieldKeys(ctx context.Context, tx pgx.Tx, typeKey string) ([]NamedField, error) {
	views, err := s.eng.TypeFields(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	out := []NamedField{}
	for _, v := range views {
		if !v.Archived {
			out = append(out, NamedField{Key: v.Key, Name: v.Name})
		}
	}
	return out, nil
}

// loadPortalSettings legge la configurazione; senza riga, i tipi con portal_enabled
// e tutti i loro campi.
func (s *Service) loadPortalSettings(ctx context.Context, tx pgx.Tx) (*PortalSettings, error) {
	ps := &PortalSettings{PhaseTexts: map[string]string{}, Types: []PortalType{}}
	var types, texts []byte
	var at time.Time
	err := tx.QueryRow(ctx, `select welcome, types, phase_texts, updated_at from portal_settings`).Scan(&ps.Welcome, &types, &texts, &at)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		ps.UpdatedAt = &at
		if err := json.Unmarshal(types, &ps.Types); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(texts, &ps.PhaseTexts); err != nil {
			return nil, err
		}
	}
	if ps.UpdatedAt == nil || len(ps.Types) == 0 {
		rows, err := tx.Query(ctx, `select key, name from element_types where portal_enabled order by name`)
		if err != nil {
			return nil, err
		}
		var k, n string
		var keys [][2]string
		if _, err := pgx.ForEachRow(rows, []any{&k, &n}, func() error { keys = append(keys, [2]string{k, n}); return nil }); err != nil {
			return nil, err
		}
		if ps.UpdatedAt == nil {
			for _, kn := range keys {
				fields, err := s.typeFieldKeys(ctx, tx, kn[0])
				if err != nil {
					return nil, err
				}
				pt := PortalType{Type: kn[0], Label: kn[1], Fields: []string{}, Standard: []string{}}
				for _, f := range fields {
					pt.Fields = append(pt.Fields, f.Key)
				}
				if kn[0] == requestType {
					pt.Label = "Nuova richiesta"
					pt.Description = "Un bisogno dell'unità: un nuovo servizio, una modifica, un adeguamento normativo."
					for _, f := range StandardFields {
						pt.Standard = append(pt.Standard, f.Key)
					}
				}
				ps.Types = append(ps.Types, pt)
			}
		}
	}
	return ps, nil
}

// PortalConfig: la configurazione per l'amministratore, con le scelte possibili.
func (s *Service) PortalConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*PortalSettings, error) {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return nil, err
	}
	ps, err := s.loadPortalSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ps.CanEdit = true
	rows, err := tx.Query(ctx, `select t.key, t.name from element_types t
		where t.module in ('strategy', 'core', 'grc') and exists (select 1 from space_types st where st.type_id = t.id)
		order by t.name`)
	if err != nil {
		return nil, err
	}
	var k, n string
	var types [][2]string
	if _, err := pgx.ForEachRow(rows, []any{&k, &n}, func() error { types = append(types, [2]string{k, n}); return nil }); err != nil {
		return nil, err
	}
	ps.Available = []AvailableType{}
	for _, kn := range types {
		fields, err := s.typeFieldKeys(ctx, tx, kn[0])
		if err != nil {
			return nil, err
		}
		ps.Available = append(ps.Available, AvailableType{Key: kn[0], Name: kn[1], Fields: fields})
	}
	ps.Standard = []NamedField{}
	for _, f := range StandardFields {
		ps.Standard = append(ps.Standard, NamedField{Key: f.Key, Name: f.Label})
	}
	ps.Phases = []PhaseText{}
	if t, err := engine.LoadType(ctx, tx, requestType); err == nil {
		desc, err := phaseDescriptions(ctx, tx, t)
		if err != nil {
			return nil, err
		}
		for _, st := range t.States {
			ps.Phases = append(ps.Phases, PhaseText{Name: st.Name, Description: desc[st.Name], Default: defaultPhaseTexts[st.Name]})
		}
	}
	return ps, nil
}

// phaseDescriptions: descrizioni delle fasi nella versione pubblicata del processo del tipo.
func phaseDescriptions(ctx context.Context, tx pgx.Tx, t *engine.TypeInfo) (map[string]string, error) {
	out := map[string]string{}
	if t.Process == nil {
		return out, nil
	}
	return versionDescriptions(ctx, tx, t.Process.VersionID)
}

func versionDescriptions(ctx context.Context, tx pgx.Tx, versionID string) (map[string]string, error) {
	out := map[string]string{}
	var raw []byte
	err := tx.QueryRow(ctx, `select definition from process_versions where id = $1`, versionID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var def struct {
		Phases []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"phases"`
	}
	_ = json.Unmarshal(raw, &def)
	for _, p := range def.Phases {
		out[p.Name] = p.Description
	}
	return out, nil
}

type PortalSettingsInput struct {
	Welcome    *string            `json:"welcome"`
	Types      *[]PortalType      `json:"types"`
	PhaseTexts *map[string]string `json:"phase_texts"`
}

// SavePortalConfig salva la configurazione; i tipi esposti diventano portal_enabled.
func (s *Service) SavePortalConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PortalSettingsInput) (*PortalSettings, error) {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return nil, err
	}
	cur, err := s.loadPortalSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Welcome != nil {
		if len(*in.Welcome) > 4000 {
			return nil, engine.TooLong("welcome", 4000, "testo troppo lungo (massimo 4.000 caratteri)")
		}
		cur.Welcome = strings.TrimSpace(*in.Welcome)
	}
	if in.PhaseTexts != nil {
		clean := map[string]string{}
		for k, v := range *in.PhaseTexts {
			if v = strings.TrimSpace(v); v != "" {
				if len(v) > 500 {
					return nil, engine.TooLong("phase_texts", 500, "fase «%s»: testo troppo lungo (massimo 500 caratteri)", k)
				}
				clean[k] = v
			}
		}
		cur.PhaseTexts = clean
	}
	if in.Types != nil {
		out := []PortalType{}
		seen := map[string]bool{}
		for _, t := range *in.Types {
			if seen[t.Type] {
				return nil, engine.InvalidParams("validation.report.portal_type_repeated", "types", map[string]any{"type": t.Type}, "tipo «%s» ripetuto", t.Type)
			}
			seen[t.Type] = true
			info, err := engine.LoadType(ctx, tx, t.Type)
			if errors.Is(err, engine.ErrNotFound) {
				return nil, engine.NotFound("types", "", "tipo «%s» inesistente", t.Type)
			}
			if err != nil {
				return nil, err
			}
			fields, err := s.typeFieldKeys(ctx, tx, t.Type)
			if err != nil {
				return nil, err
			}
			known := map[string]bool{}
			for _, f := range fields {
				known[f.Key] = true
			}
			t.Label, t.Description = strings.TrimSpace(t.Label), strings.TrimSpace(t.Description)
			if t.Label == "" {
				t.Label = info.Name
			}
			if len(t.Label) > 80 || len(t.Description) > 400 {
				return nil, engine.InvalidParams("validation.report.portal_type_text_limits", "types", map[string]any{"type": t.Type}, "tipo «%s»: nome fino a 80 caratteri, descrizione fino a 400", t.Type)
			}
			if t.Fields == nil {
				t.Fields = []string{}
			}
			for _, f := range t.Fields {
				if !known[f] {
					return nil, engine.InvalidParams("validation.report.portal_field_not_of_type", "types", map[string]any{"field": f, "type": t.Type}, "il campo «%s» non è del tipo «%s»", f, t.Type)
				}
			}
			if t.Standard == nil {
				t.Standard = []string{}
			}
			for _, f := range t.Standard {
				if !standardKnown(f) || t.Type != requestType {
					return nil, engine.InvalidParams("validation.report.portal_data_unavailable", "types", map[string]any{"field": f, "type": t.Type}, "dato «%s» non disponibile per il tipo «%s»", f, t.Type)
				}
			}
			out = append(out, t)
		}
		cur.Types = out
		keys := make([]string, 0, len(out))
		for _, t := range out {
			keys = append(keys, t.Type)
		}
		if entries, _, err := s.storedEntries(ctx, tx); err == nil {
			for _, e := range entries {
				keys = append(keys, e.Type)
			}
		}
		if _, err := tx.Exec(ctx, `update element_types set portal_enabled = (key = any($1)), updated_at = now()
			where portal_enabled <> (key = any($1))`, keys); err != nil {
			return nil, err
		}
	}
	types, _ := json.Marshal(cur.Types)
	texts, _ := json.Marshal(cur.PhaseTexts)
	if _, err := tx.Exec(ctx, `insert into portal_settings (tenant_id, welcome, types, phase_texts, updated_by, updated_at)
		values (app_tenant(), $1, $2, $3, $4, now())
		on conflict (tenant_id) do update set welcome = excluded.welcome, types = excluded.types, phase_texts = excluded.phase_texts,
			updated_by = excluded.updated_by, updated_at = now()`, cur.Welcome, types, texts, nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "portal.settings.update", EntityType: "portal_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"types": len(cur.Types)}}); err != nil {
		return nil, err
	}
	return s.PortalConfig(ctx, tx, actor)
}

// ---------------------------------------------------------------------------
// Vista del richiedente

// PortalTypeView è un tipo esposto con i campi da compilare.
type PortalTypeView struct {
	Type        string             `json:"type"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Fields      []engine.FieldView `json:"fields"`
	Standard    []NamedField       `json:"standard"`
}

type Draft struct {
	ID    string         `json:"id"`
	Entry string         `json:"entry"` // voce di catalogo (senza catalogo, la chiave del tipo)
	Type  string         `json:"type"`
	Title string         `json:"title"`
	Data  map[string]any `json:"data"`
	Step  int            `json:"step"`
	// Files: gli allegati già caricati nel modulo (diventano allegati della richiesta all'invio).
	Files     []DraftFile `json:"files"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// MyRequest è una richiesta nell'elenco «Le mie richieste».
type MyRequest struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	TypeName  string    `json:"type_name"`
	Phase     string    `json:"phase"`
	Category  string    `json:"category"`
	Text      string    `json:"text"` // la fase in parole semplici
	Step      int       `json:"step"` // posizione nel percorso principale (1…), 0 fuori percorso
	Steps     int       `json:"steps"`
	Comments  int       `json:"comments"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Returned: rimandata al richiedente (tornata nella prima fase da un'altra, per mano di qualcun altro):
	// la home del portale la mette in evidenza, non tra le altre.
	Returned bool `json:"returned,omitempty"`
	// Asked: chi la segue ha fatto una domanda a cui il richiedente non ha ancora risposto (C12).
	Asked bool `json:"asked,omitempty"`
	// Role: il ruolo di chi guarda quando non è il richiedente (sponsor, referente di business): B10.
	Role string `json:"role,omitempty"`
}

type Portal struct {
	Welcome string           `json:"welcome"`
	Types   []PortalTypeView `json:"types"`
	// Entries: le voci del catalogo che la persona può usare, ciascuna con il suo modulo.
	Entries []EntryView  `json:"entries"`
	Units   []NamedField `json:"units"`
	// MyUnit è l'unità di cui la persona fa parte (org_unit_members): il portale la propone già scelta.
	MyUnit   string      `json:"my_unit"`
	Drafts   []Draft     `json:"drafts"`
	Requests []MyRequest `json:"requests"`
}

// Portal è la pagina del richiedente: benvenuto, tipi, bozze e richieste.
func (s *Service) Portal(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Portal, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	ps, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Portal{Welcome: ps.Welcome, Types: []PortalTypeView{}, Entries: []EntryView{}, Units: []NamedField{}, Drafts: []Draft{}}
	for _, e := range entries {
		if !e.Active {
			continue
		}
		if e.GroupID != "" {
			var in bool
			if err := tx.QueryRow(ctx, `select $2::uuid in (select member_groups($1))`, actor.MemberID, e.GroupID).Scan(&in); err != nil {
				return nil, err
			}
			if !in {
				continue
			}
		}
		v, err := s.entryView(ctx, tx, e, e.Form)
		if err != nil {
			return nil, err
		}
		out.Entries = append(out.Entries, *v)
	}
	for _, t := range ps.Types {
		v, err := s.typeView(ctx, tx, t)
		if err != nil {
			return nil, err
		}
		if v != nil {
			out.Types = append(out.Types, *v)
		}
	}
	if out.Units, out.MyUnit, err = s.unitsFor(ctx, tx, actor); err != nil {
		return nil, err
	}
	if out.Drafts, err = s.drafts(ctx, tx, actor); err != nil {
		return nil, err
	}
	out.Requests, err = s.myRequests(ctx, tx, actor, ps)
	return out, err
}

func (s *Service) typeView(ctx context.Context, tx pgx.Tx, t PortalType) (*PortalTypeView, error) {
	views, err := s.eng.TypeFields(ctx, tx, t.Type)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v := &PortalTypeView{Type: t.Type, Label: t.Label, Description: t.Description, Fields: []engine.FieldView{}, Standard: []NamedField{}}
	for _, key := range t.Fields {
		for _, f := range views {
			if f.Key == key && !f.Archived {
				v.Fields = append(v.Fields, f)
			}
		}
	}
	for _, f := range StandardFields {
		if slices.Contains(t.Standard, f.Key) {
			v.Standard = append(v.Standard, NamedField{Key: f.Key, Name: f.Label})
		}
	}
	return v, nil
}

// mineSQL: le richieste di cui il membro $1 è segnalatore o richiedente.
const mineSQL = `(e.reporter_id = $1 or exists (select 1 from stakeholders sh
	join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'requester'
	where sh.element_id = e.id and sh.member_id = $1))`

// involvedSQL: le richieste che la persona $1 vede nel portale. Sono le sue (mineSQL) e quelle in cui ha un
// ruolo di sponsor o di referente di business, anche se non le ha aperte lei (B10): le legge, senza poterle
// modificare, ritirare o rimandare.
const involvedSQL = `(` + mineSQL + ` or exists (select 1 from stakeholders sh2
	join stakeholder_roles r2 on r2.tenant_id = sh2.tenant_id and r2.id = sh2.role_id and r2.key in ('sponsor', 'business_owner')
	where sh2.element_id = e.id and (sh2.member_id = $1::uuid or sh2.group_id in (select member_groups($1::uuid)))))`

func (s *Service) myRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, ps *PortalSettings) ([]MyRequest, error) {
	rows, err := tx.Query(ctx, `
		select e.id, coalesce(e.ref, ''), e.title, t.name, t.key, coalesce(o.name, ''), coalesce(o.category, ''),
		       (select count(*) from comments c where c.element_id = e.id and c.deleted_at is null),
		       coalesce(o.category = 'todo' and (select coalesce(a.removed->>'name', '') <> '' and a.added->>'name' = o.name and a.actor_id is distinct from $1
		         from activities a where a.element_id = e.id and a.kind = 'state' order by a.created_at desc, a.id desc limit 1), false),
		       e.created_at, e.updated_at,
		       exists (select 1 from clarifications cl where cl.element_id = e.id and cl.kind = 'ask' and cl.answered_at is null),
		       case when `+mineSQL+` then '' else coalesce((select string_agg(distinct r3.name, ', ' order by r3.name) from stakeholders sh3
		         join stakeholder_roles r3 on r3.tenant_id = sh3.tenant_id and r3.id = sh3.role_id and r3.key in ('sponsor', 'business_owner')
		         where sh3.element_id = e.id and (sh3.member_id = $1::uuid or sh3.group_id in (select member_groups($1::uuid)))), '') end
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and `+involvedSQL+`
		order by e.updated_at desc limit 200`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := []MyRequest{}
	typeKeys := map[string]string{}
	var r MyRequest
	var tk string
	if _, err := pgx.ForEachRow(rows, []any{&r.ID, &r.Key, &r.Title, &r.TypeName, &tk, &r.Phase, &r.Category, &r.Comments, &r.Returned, &r.CreatedAt, &r.UpdatedAt, &r.Asked, &r.Role}, func() error {
		out = append(out, r)
		typeKeys[r.ID] = tk
		return nil
	}); err != nil {
		return nil, err
	}
	paths := map[string][]string{}
	for i := range out {
		tk := typeKeys[out[i].ID]
		if _, ok := paths[tk]; !ok {
			paths[tk] = nil
			if t, err := engine.LoadType(ctx, tx, tk); err == nil {
				for _, st := range t.States {
					if !st.OffPath {
						paths[tk] = append(paths[tk], st.Name)
					}
				}
			}
		}
		out[i].Steps = len(paths[tk])
		out[i].Step = slices.Index(paths[tk], out[i].Phase) + 1
		// Un rientro fuori percorso (es. progetto annullato) è una decisione
		// interna. Solo chi apre la richiesta può completare nuovamente la bozza.
		out[i].Returned = out[i].Returned && out[i].Step == 1 && out[i].Role == ""
		out[i].Asked = out[i].Asked && out[i].Role == ""
		out[i].Text = plainText(ps, out[i].Phase, "")
		if out[i].Role != "" && out[i].Text == defaultPhaseTexts["Bozza"] {
			out[i].Text = draftReadOnly // N9: chi la legge soltanto non la modifica né la invia
		}
	}
	return out, nil
}

func plainText(ps *PortalSettings, phase, processDesc string) string {
	if t := ps.PhaseTexts[phase]; t != "" {
		return t
	}
	if t := defaultPhaseTexts[phase]; t != "" {
		return t
	}
	return processDesc
}

// PortalRequest è la richiesta vista dal richiedente.
type PortalRequest struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	TypeName    string     `json:"type_name"`
	Phase       string     `json:"phase"`
	Category    string     `json:"category"`
	Text        string     `json:"text"`
	Path        []PathStep `json:"path"`
	// Outcome: come è finita una richiesta chiusa o respinta (in quale fase, quando, per mano di chi, con quale motivo).
	Outcome *Outcome `json:"outcome,omitempty"`
	// Delivered: cosa è stato consegnato (progetto, rilascio e data in produzione), per una richiesta conclusa.
	Delivered *Delivered `json:"delivered,omitempty"`
	// Project: il progetto nato dalla richiesta e il suo avanzamento (portal_progetto.go); assente se non c'è.
	Project *PortalProject `json:"project,omitempty"`
	// ContinuesIn: un'altra richiesta del richiedente la riprende («riproposta come DEM-19»).
	ContinuesIn *KeyTitle `json:"continues_in,omitempty"`
	NextStep    string    `json:"next_step"`
	// NextAsk: che cosa serve da chi guarda nel passo che viene (B1).
	NextAsk    string   `json:"next_ask"`
	FollowedBy []Person `json:"followed_by"`
	// Asks: i documenti del progetto collegato che la persona scrive o approva (B2).
	Asks []DocAsk `json:"asks"`
	// Clarifications: domande di chi la segue (aperte in cima) e le risposte; anche le domande dei rimandi in bozza (C12, C13).
	Clarifications []Clarification `json:"clarifications"`
	// CanAnswer: chi guarda è il richiedente e può rispondere alle domande aperte.
	CanAnswer bool `json:"can_answer"`
	// MyRole: il ruolo di chi guarda quando non è il richiedente (sponsor, referente): la pagina è di sola lettura (B10).
	MyRole  string       `json:"my_role,omitempty"`
	Data    []LabelValue `json:"data"`
	Actions []Action     `json:"actions"` // passaggi che il richiedente può fare (invia, ritira)
	// Withdraw: «Non mi serve più» (ritiro subito o richiesta di chiusura), C16.
	Withdraw *WithdrawInfo `json:"withdraw,omitempty"`
	// Returned: l'ultimo passaggio di fase con il commento di chi l'ha fatto (rimandata in bozza,
	// respinta, sospesa…): il richiedente sa che cosa correggere o perché.
	Returned *ReturnNote `json:"returned,omitempty"`
	// Edit: la richiesta è in bozza e il richiedente la modifica con il modulo del portale già compilato.
	Edit *PortalEdit `json:"edit,omitempty"`
	// Nudge: «Sollecita» chi la segue (C7); assente se non c'è nessuno a cui scrivere.
	Nudge *NudgeInfo `json:"nudge,omitempty"`
	// SponsorNote: manca lo sponsor e chi lo indicherà.
	SponsorNote string    `json:"sponsor_note,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ReturnNote è l'ultimo passaggio di fase con il suo commento.
type ReturnNote struct {
	Kind    string    `json:"kind"` // back: tornata in bozza; outcome: respinta, sospesa, ritirata…
	From    string    `json:"from"`
	To      string    `json:"to"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Comment string    `json:"comment"`
}

// PortalEdit è la richiesta in bozza nel formato del modulo del portale (come una bozza del wizard).
type PortalEdit struct {
	Entry       string         `json:"entry"`
	Title       string         `json:"title"`
	Data        map[string]any `json:"data"`
	Version     int            `json:"version"`
	SponsorName string         `json:"sponsor_name,omitempty"`
	// Sent: la richiesta è già stata inviata e non è ancora presa in carico: si corregge, non si reinvia.
	Sent bool `json:"sent,omitempty"`
}

// Outcome è l'ultimo passaggio di una richiesta conclusa (chiusa, respinta, ritirata).
type Outcome struct {
	From    string    `json:"from"`
	At      time.Time `json:"at"`
	By      string    `json:"by,omitempty"`
	Comment string    `json:"comment,omitempty"`
}

// KeyTitle è un elemento citato con chiave e titolo.
type KeyTitle struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Delivered: «Cosa è stato consegnato» di una richiesta conclusa.
type Delivered struct {
	Project    *KeyTitle  `json:"project,omitempty"`
	Release    string     `json:"release,omitempty"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
}

type PathStep struct {
	Name  string `json:"name"`
	State string `json:"state"` // done | current | stopped | todo (stopped: la fase in cui una richiesta respinta si è fermata)
	// At: per un passo fatto quando è stato completato, per quello corrente da quando c'è (B7).
	At *time.Time `json:"at,omitempty"`
}

// Contact è una persona da cui farsi rispondere, con l'indirizzo se c'è (C7).
type Contact struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type Person struct {
	Role string `json:"role"`
	Name string `json:"name"`
	// Contacts: la persona stessa o, se il ruolo è di un gruppo, alcune persone del gruppo da cui farsi rispondere.
	Contacts []Contact `json:"contacts"`
	Group    bool      `json:"group,omitempty"`
}

// DocAsk è un documento del progetto collegato che la persona scrive o approva («Cosa ti chiederemo», B2).
type DocAsk struct {
	Name         string `json:"name"`
	Project      string `json:"project"`
	Phase        string `json:"phase,omitempty"`
	Status       string `json:"status"` // pending | delivered | accepted
	Author       bool   `json:"author"`
	Approver     bool   `json:"approver"`
	PageKey      string `json:"page_key,omitempty"`
	PageState    string `json:"page_state,omitempty"`
	PageCategory string `json:"page_category,omitempty"`
}

type LabelValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Action struct {
	To              string `json:"to"`
	Label           string `json:"label"`
	CommentRequired bool   `json:"comment_required"`
	Blocked         string `json:"blocked,omitempty"`
	// Missing: i campi obbligatori che mancano per il passaggio (B5): il portale li scrive sotto il pulsante spento.
	Missing []string `json:"missing,omitempty"`
}

// PortalRequest: solo le richieste del membro (segnalatore o richiedente).
func (s *Service) PortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*PortalRequest, error) {
	// Chi non può aprire richieste (il Lettore) non ha richieste «sue» nel portale, ma se deve decidere un passo
	// di approvazione la richiesta la apre comunque: sotto, solo dal lato di chi decide.
	portale := canPortal(actor)
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	var mine, onlyDecides bool
	var myRole string
	if portale {
		if err := tx.QueryRow(ctx, `select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = $2 and t.portal_enabled and `+mineSQL+`)`, actor.MemberID, el.ID).Scan(&mine); err != nil {
			return nil, err
		}
	}
	// Sponsor e referente di business (B10): la richiesta la leggono nel portale, di sola lettura come chi decide.
	if !mine && portale {
		if err := tx.QueryRow(ctx, `select coalesce(string_agg(distinct r.name, ', ' order by r.name), '') from stakeholders sh
			join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key in ('sponsor', 'business_owner')
			join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id
			join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
			where sh.element_id = $2 and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			  and (sh.member_id = $1::uuid or sh.group_id in (select member_groups($1::uuid)))`, actor.MemberID, el.ID).Scan(&myRole); err != nil {
			return nil, err
		}
		if myRole != "" {
			mine, onlyDecides = true, true
		}
	}
	// Anche chi deve decidere (o ha deciso) un passo di approvazione sulla richiesta, come lo sponsor che non
	// l'ha aperta, la apre dal portale: ci trova il riquadro «Tocca a te decidere» (verifica Voltaria, G8), e
	// dopo la decisione la pagina non sparisce. Non ne guadagna altro: i passaggi di fase e la modifica
	// restano di chi l'ha aperta.
	if !mine {
		if err := tx.QueryRow(ctx, `select exists (select 1 from approval_requests rq
			join approval_steps st on st.tenant_id = rq.tenant_id and st.request_id = rq.id
			where rq.element_id = $2
			  and (st.decided_by = $1::uuid or exists (select 1 from approval_step_assignees a where a.step_id = st.id
			    and (a.member_id = $1::uuid or a.group_id in (select member_groups($1::uuid))))))`, actor.MemberID, el.ID).Scan(&mine); err != nil {
			return nil, err
		}
		if !mine {
			if !portale {
				return nil, engine.ErrForbidden
			}
			return nil, engine.ErrNotFound
		}
		onlyDecides = true
	}
	ps, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &PortalRequest{ID: el.ID, Key: el.Key, Title: el.Title, Description: el.BodyText, TypeName: el.TypeName,
		Phase: el.State, Category: el.StateCategory, CreatedAt: el.CreatedAt, UpdatedAt: el.UpdatedAt,
		Path: []PathStep{}, FollowedBy: []Person{}, Data: []LabelValue{}, Actions: []Action{}, Asks: []DocAsk{}, Clarifications: []Clarification{}, MyRole: myRole}
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	desc := map[string]string{}
	if el.ProcessVersionID != nil {
		if desc, err = versionDescriptions(ctx, tx, *el.ProcessVersionID); err != nil {
			return nil, err
		}
	}
	out.Text = plainText(ps, el.State, desc[el.State])
	// Chi legge una bozza senza averla aperta (sponsor, referente) non può modificarla né inviarla (N9).
	if onlyDecides && out.Text == defaultPhaseTexts["Bozza"] {
		out.Text = draftReadOnly
	}
	var main []string
	for _, p := range phases {
		if !p.OffPath {
			main = append(main, p.Name)
		}
	}
	cur := slices.Index(main, el.State)
	// Le date dei passi (B7): da quando la richiesta è in ogni fase, dalla storia dei passaggi.
	entered, err := phaseEntries(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(main) > 0 {
		if _, ok := entered[main[0]]; !ok {
			entered[main[0]] = el.CreatedAt
		}
	}
	// Una richiesta conclusa o respinta: come è finita, e in quale fase si è fermata (la lista dei passi la segna).
	stoppedAt := -1
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		if out.Outcome, err = lastOutcome(ctx, tx, el); err != nil {
			return nil, err
		}
		if cur < 0 && out.Outcome != nil && el.StateCategory == "cancelled" {
			stoppedAt = slices.Index(main, out.Outcome.From)
			// Respinta da una fase fuori percorso («Da ridecidere»): si è fermata nell'ultima fase del percorso in cui è
			// entrata. È quella che si dice, perché la lista dei passi non ha l'altra (B6).
			if stoppedAt < 0 {
				for i, name := range main {
					if at, ok := entered[name]; ok && (stoppedAt < 0 || !at.Before(entered[main[stoppedAt]])) {
						stoppedAt = i
					}
				}
				if stoppedAt >= 0 {
					out.Outcome.From = main[stoppedAt]
				}
			}
		}
		if el.StateCategory == "done" {
			if out.Delivered, err = deliveredOf(ctx, tx, el.ID); err != nil {
				return nil, err
			}
		}
		if el.StateCategory == "cancelled" {
			if out.ContinuesIn, err = continuesIn(ctx, tx, actor, el, out.Outcome); err != nil {
				return nil, err
			}
		}
	}
	// Il progetto nato dalla richiesta: chi la segue dal portale ne vede l'avanzamento senza aprirlo.
	if el.TypeKey == requestType {
		if out.Project, err = s.portalProject(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	}
	for i, name := range main {
		st := "todo"
		switch {
		case cur >= 0 && i < cur, stoppedAt >= 0 && i < stoppedAt:
			st = "done"
		case i == cur:
			st = "current"
		case i == stoppedAt:
			st = "stopped"
		}
		step := PathStep{Name: name, State: st}
		switch st {
		case "done":
			// Il passo è fatto quando entra il successivo; se è stato saltato vale quando è entrato lui.
			at, ok := entered[name]
			if i+1 < len(main) {
				if nx, has := entered[main[i+1]]; has && (!ok || nx.After(at)) {
					at, ok = nx, true
				}
			}
			if ok {
				step.At = &at
			}
		case "current":
			if at, ok := entered[name]; ok {
				step.At = &at
			}
		case "stopped":
			at := out.Outcome.At
			step.At = &at
		}
		out.Path = append(out.Path, step)
	}
	switch {
	case el.StateCategory == "done" || el.StateCategory == "cancelled":
		out.NextStep = "Nessuno: la richiesta è conclusa."
	// «Inviala» vale per la richiesta del richiedente; per un progetto (o altro) si dice la fase che viene
	// e cosa vi succede, come per le fasi successive (verifica di usabilità B12).
	case cur == 0 && el.StateCategory == "todo" && len(main) > 1 && el.TypeKey == demand.TypeKey:
		if onlyDecides {
			out.NextStep = "Quando è completa, la invierà chi l'ha aperta: passerà a «" + portalPhaseName(main[1]) + "»."
		} else {
			out.NextStep = "Quando è completa, inviala: passerà a «" + portalPhaseName(main[1]) + "»."
		}
	case cur >= 0 && cur+1 < len(main):
		nx := main[cur+1]
		t := plainText(ps, nx, desc[nx])
		nxName := portalPhaseName(nx)
		if rest, ok := strings.CutPrefix(t, afterApproval); ok || strings.EqualFold(main[cur], "Approvazione") {
			// Finché la decisione non c'è, la richiesta non è approvata: il passo che viene vale «se viene approvata».
			if ok {
				t = rest
			}
			out.NextStep = "Se viene approvata, passa a «" + nxName + "»"
			if t != "" {
				out.NextStep += ": " + strings.TrimSuffix(lowerFirst(t), ".") + "."
			} else {
				out.NextStep += "."
			}
		} else {
			out.NextStep = "«" + nxName + "»"
			if t != "" {
				out.NextStep += ": " + strings.TrimSuffix(lowerFirst(t), ".") + "."
			}
		}
	case cur < 0:
		out.NextStep = "Ti avviseremo quando la richiesta riprende."
	}
	// Chi la segue: demand manager, project manager, PMO (persone o gruppi).
	rows, err := tx.Query(ctx, `select r.name, coalesce(m.display_name, g.name, ''), coalesce(m.email, ''), coalesce(sh.group_id::text, '')
		from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where sh.element_id = $1 and r.key in ('demand_manager', 'project_manager', 'pmo', 'business_owner', 'sponsor')
		order by array_position(array['project_manager', 'demand_manager', 'pmo', 'sponsor', 'business_owner'], r.key), 2`, el.ID)
	if err != nil {
		return nil, err
	}
	type follower struct{ role, name, email, group string }
	followers, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (follower, error) {
		var f follower
		err := r.Scan(&f.role, &f.name, &f.email, &f.group)
		return f, err
	})
	if err != nil {
		return nil, err
	}
	for _, f := range followers {
		if f.name == "" {
			continue
		}
		p := Person{Role: f.role, Name: f.name, Contacts: []Contact{}, Group: f.group != ""}
		if f.group != "" {
			// Di un gruppo si indicano alcune persone da cui farsi rispondere («chi chiamo?»).
			if p.Contacts, err = groupContacts(ctx, tx, f.group, 3); err != nil {
				return nil, err
			}
		} else {
			p.Contacts = []Contact{{Name: f.name, Email: f.email}}
		}
		out.FollowedBy = append(out.FollowedBy, p)
	}
	// I dati inseriti dal richiedente (solo i campi che il portale gli mostra).
	var pt *PortalType
	for i := range ps.Types {
		if ps.Types[i].Type == el.TypeKey {
			pt = &ps.Types[i]
		}
	}
	if pt != nil {
		if el.TypeKey == requestType {
			if err := s.standardValues(ctx, tx, el.ID, pt.Standard, &out.Data); err != nil {
				return nil, err
			}
		}
		views, err := s.eng.FieldViews(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		// Con le voci del catalogo salvate, il richiedente rivede solo i campi che un modulo gli chiede: gli altri
		// (tipo di intervento, programma, stream…) li scrive chi lavora la richiesta (C9).
		offered := map[string]bool{}
		for _, e := range entries {
			if e.Type != el.TypeKey {
				continue
			}
			for _, st := range e.Form.Steps {
				for _, f := range st.Fields {
					if !f.Std {
						offered[f.Key] = true
					}
				}
			}
		}
		// E non quelli che ha scritto solo chi lavora la richiesta: se un campo era vuoto e la prima persona a scriverlo
		// non è chi l'ha aperta (e chi l'ha aperta non lo ha mai toccato), il valore è di chi la segue, non suo.
		byOthers := map[string]bool{}
		arows, err := tx.Query(ctx, `select f.field_key from (
				select distinct on (field_key) field_key, actor_id, removed from activities
				where element_id = $1 and kind = 'field' and field_key like 'fields.%'
				order by field_key, created_at, id) f
			where (f.removed is null or f.removed in ('null'::jsonb, '""'::jsonb)) and f.actor_id is distinct from $2::uuid
			  and not exists (select 1 from activities a2 where a2.element_id = $1 and a2.kind = 'field' and a2.field_key = f.field_key
			    and a2.actor_id = $2::uuid)`, el.ID, el.ReporterID)
		if err != nil {
			return nil, err
		}
		var fk string
		if _, err := pgx.ForEachRow(arows, []any{&fk}, func() error {
			byOthers[strings.TrimPrefix(fk, "fields.")] = true
			return nil
		}); err != nil {
			return nil, err
		}
		for _, key := range pt.Fields {
			if len(entries) > 0 && !offered[key] {
				continue
			}
			if byOthers[key] {
				continue
			}
			for _, f := range views {
				// Nel portale solo ciò che serve a chi chiede: non il canale (lo compila il portale) né i campi che
				// il processo chiede più avanti a chi la segue (classificazione, piano di rilascio…).
				if internalField(f) {
					continue
				}
				if f.Key == key && f.Visible && f.Value != nil {
					out.Data = append(out.Data, LabelValue{Label: f.Name, Value: fieldText(f)})
				}
			}
		}
	}
	// Passaggi che il richiedente può fare da qui (inviare la bozza, ritirarla).
	var trs []engine.TransitionView
	if !onlyDecides {
		if trs, err = s.eng.Available(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	// «Non mi serve più» (C16): sempre presente finché la richiesta è aperta; ritira subito dove il processo lo
	// lascia fare, altrimenti chiede la chiusura. I passaggi verso una fase annullata escono dall'elenco.
	if !onlyDecides && canPortal(actor) {
		if out.Withdraw, trs, err = s.withdrawInfo(ctx, tx, el, trs); err != nil {
			return nil, err
		}
	}
	for _, t := range trs {
		a := Action{To: t.To, Label: t.Label, CommentRequired: t.CommentRequired}
		if len(t.Blocked) > 0 {
			a.Blocked = strings.Join(t.Blocked, "; ")
		}
		a.Missing = t.Missing
		for _, g := range t.Gates {
			if !g.Passed && a.Blocked == "" {
				a.Blocked = g.Message
			}
		}
		out.Actions = append(out.Actions, a)
	}
	if !onlyDecides && canPortal(actor) && el.TypeKey == requestType && el.StateCategory != "done" && el.StateCategory != "cancelled" &&
		!(cur == 0 && el.StateCategory == "todo") {
		if out.Nudge, err = nudgeInfo(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	if out.Returned, err = lastReturn(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if out.Returned != nil && out.Returned.Kind == "back" && (cur != 0 || onlyDecides) {
		out.Returned.Kind = "outcome"
	}
	if out.Clarifications, err = clarifications(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	out.CanAnswer = !onlyDecides
	// Una richiesta conclusa o respinta non chiede più documenti a nessuno.
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		if out.Asks, err = requestDocs(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	draft := cur == 0 && el.StateCategory == "todo" && len(main) > 1 && el.TypeKey == demand.TypeKey
	out.NextAsk = nextAsk(ps, main, cur, desc, out.Asks, el.StateCategory, draft, onlyDecides)
	if el.TypeKey == requestType && el.StateCategory != "done" && el.StateCategory != "cancelled" {
		// Chi indicherà lo sponsor, finché manca: il demand manager che segue la richiesta, se c'è.
		var hasSponsor bool
		var dm, dmGroup string
		if err := tx.QueryRow(ctx, `select exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
				where sh.element_id = $1 and r.key = 'sponsor'),
			coalesce((select m.display_name from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
				join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
				where sh.element_id = $1 and r.key = 'demand_manager' order by m.display_name limit 1), ''),
			coalesce((select g.name from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
				join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
				where sh.element_id = $1 and r.key = 'demand_manager' order by g.name limit 1), '')`, el.ID).Scan(&hasSponsor, &dm, &dmGroup); err != nil {
			return nil, err
		}
		if !hasSponsor {
			switch {
			case dm != "":
				out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà " + dm + " (demand manager) durante la valutazione."
			case dmGroup != "":
				out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il gruppo «" + dmGroup + "» durante la valutazione."
			default:
				out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il demand manager durante la valutazione."
			}
		}
	}
	if onlyDecides {
		return out, nil
	}
	if out.Edit, err = s.portalEdit(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return out, nil
}

// portalPhaseNames: le fasi che chi chiede legge con un nome da persona. Sono le stesse etichette del portale
// (`portale.fase.*` nel frontend, usePortalPhase): il «prossimo passo» deve chiamare le fasi come la lista dei passi.
var portalPhaseNames = map[string]string{
	"Triage":           "Prima lettura",
	"Prioritizzazione": "In graduatoria",
}

func portalPhaseName(name string) string {
	if n, ok := portalPhaseNames[name]; ok {
		return n
	}
	return name
}

// internalField: un campo del processo che il richiedente non compila (il canale o un campo richiesto solo da una fase
// successiva, come il modulo del portale già nasconde).
func internalField(f engine.FieldView) bool {
	return portalChannel(f) != nil || (!f.Required && f.RequiredFrom != "")
}

// lastOutcome: l'ultimo passaggio di fase di una richiesta conclusa, anche senza motivo e anche se l'ha fatto chi guarda.
func lastOutcome(ctx context.Context, tx pgx.Tx, el *engine.Element) (*Outcome, error) {
	var o Outcome
	var to string
	err := tx.QueryRow(ctx, `select coalesce(a.removed->>'name', ''), coalesce(a.added->>'name', ''), coalesce(a.added->>'comment', ''),
		coalesce(m.display_name, ''), a.created_at
		from activities a left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
		where a.element_id = $1 and a.kind = 'state'
		order by a.created_at desc, (a.added->>'name' = $2) desc, a.id desc limit 1`, el.ID, el.State).
		Scan(&o.From, &to, &o.Comment, &o.By, &o.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if to != el.State {
		return nil, nil
	}
	o.Comment = strings.TrimSpace(o.Comment)
	return &o, nil
}

// deliveredOf: che cosa ha prodotto una richiesta conclusa: il progetto che la realizza, l'ultimo rilascio in produzione
// dei change che la citano e la sua data.
func deliveredOf(ctx context.Context, tx pgx.Tx, requestID string) (*Delivered, error) {
	var d Delivered
	var key, title string
	err := tx.QueryRow(ctx, `select coalesce(pj.ref, ''), pj.title from project_requests pr
		join elements pj on pj.tenant_id = pr.tenant_id and pj.id = pr.project_id and pj.deleted_at is null
		  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
		where pr.request_id = $1`, requestID).Scan(&key, &title)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case key != "":
		d.Project = &KeyTitle{Key: key, Title: title}
	}
	var version string
	var at time.Time
	err = tx.QueryRow(ctx, `select r.version, r.released_at from changes c
		join releases r on r.tenant_id = c.tenant_id and r.change_id = c.id
		join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id and en.is_production
		where c.request_element_id = $1 order by r.released_at desc limit 1`, requestID).Scan(&version, &at)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		d.Release, d.ReleasedAt = version, &at
	}
	if d.Project == nil && d.Release == "" {
		return nil, nil
	}
	return &d, nil
}

var requestKeyRe = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-\d+\b`)

// continuesIn: un'altra richiesta della persona che riprende questa («riproposta come DEM-19»): la chiave citata nel
// motivo della chiusura, oppure in un commento che dice che è ripresa altrove, se è una richiesta che vede nel portale.
func continuesIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, o *Outcome) (*KeyTitle, error) {
	var keys []string
	if o != nil {
		keys = requestKeyRe.FindAllString(o.Comment, 5)
	}
	rows, err := tx.Query(ctx, `select c.body_text from comments c where c.element_id = $1 and c.deleted_at is null and not c.visibility_limited
		and c.body_text ~* '(ripropost|ripres[ao]|riprend|continua in|sostituit)' order by c.created_at desc limit 5`, el.ID)
	if err != nil {
		return nil, err
	}
	texts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, t := range texts {
		keys = append(keys, requestKeyRe.FindAllString(t, 5)...)
	}
	for _, k := range keys {
		if k == el.Key {
			continue
		}
		var out KeyTitle
		err := tx.QueryRow(ctx, `select e.ref, e.title from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
			where e.ref = $2 and e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			  and `+involvedSQL, actor.MemberID, k).Scan(&out.Key, &out.Title)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &out, nil
	}
	return nil, nil
}

// phaseEntries: quando la richiesta è entrata per l'ultima volta in ogni fase, dalla storia dei passaggi.
func phaseEntries(ctx context.Context, tx pgx.Tx, elementID string) (map[string]time.Time, error) {
	rows, err := tx.Query(ctx, `select a.added->>'name', max(a.created_at) from activities a
		where a.element_id = $1 and a.kind = 'state' and coalesce(a.added->>'name', '') <> '' group by 1`, elementID)
	if err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	var name string
	var at time.Time
	if _, err := pgx.ForEachRow(rows, []any{&name, &at}, func() error {
		out[name] = at
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// groupContacts: alcune persone attive del gruppo, con l'indirizzo, da cui farsi rispondere. Chi amministra
// l'organizzazione non è una persona a cui rivolgersi per una richiesta (C7): compare solo se nel gruppo non c'è nessun altro.
func groupContacts(ctx context.Context, tx pgx.Tx, groupID string, limit int) ([]Contact, error) {
	scan := func(r pgx.CollectableRow) (Contact, error) {
		var c Contact
		err := r.Scan(&c.Name, &c.Email)
		return c, err
	}
	rows, err := tx.Query(ctx, `select m.display_name, coalesce(m.email, '') from group_effective_members($1::uuid) gm(member_id)
		join members m on m.id = gm.member_id and m.status = 'active' and m.member_type in ('standard', 'guest')
		where not exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and r.permissions && array['*', 'tenant.admin'] and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
		order by m.display_name limit $2`, groupID, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		// Solo amministratori nel gruppo: meglio loro di nessuno.
		rows, err := tx.Query(ctx, `select m.display_name, coalesce(m.email, '') from group_effective_members($1::uuid) gm(member_id)
			join members m on m.id = gm.member_id and m.status = 'active' and m.member_type in ('standard', 'guest')
			order by m.display_name limit $2`, groupID, limit)
		if err != nil {
			return nil, err
		}
		if out, err = pgx.CollectRows(rows, scan); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []Contact{}
	}
	return out, nil
}

// requestDocs: i documenti del progetto collegato alla richiesta (project_requests) che la persona scrive (autrice
// indicata dal piano documentale) o approva (revisore della pagina): «Cosa ti chiederemo» (B2). Solo l'elenco: la
// scrittura è nell'editor dei documenti del portale (modulo pianodoc).
func requestDocs(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]DocAsk, error) {
	out := []DocAsk{}
	if !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select de.title, coalesce(pj.ref, ''), coalesce(ph.name, ''), d.status,
		       coalesce(d.author_member_id = $1::uuid, false) or coalesce(d.author_group_id in (select member_groups($1::uuid)), false),
		       exists (select 1 from stakeholders sh join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
		         where sh.element_id = d.kb_page_id and (sh.member_id = $1::uuid or sh.group_id in (select member_groups($1::uuid)))),
		       coalesce(pe.ref, ''), coalesce(po.name, ''), coalesce(po.category, '')
		from ext_deliverable d
		join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
		join elements pj on pj.tenant_id = d.tenant_id and pj.id = d.project_id and pj.deleted_at is null
		  and (pj.confidential_root_id is null or conf_viewer_ok(pj.confidential_root_id))
		left join elements pe on pe.tenant_id = d.tenant_id and pe.id = d.kb_page_id and pe.deleted_at is null
		left join options po on po.tenant_id = pe.tenant_id and po.id = pe.state_id
		left join plan_phases ph on ph.tenant_id = d.tenant_id and ph.id = d.plan_phase_id
		where d.internal and d.status <> 'cancelled'
		  -- un progetto chiuso o annullato non chiede più i documenti ancora da scrivere
		  and not (d.status = 'pending' and pj.resolved_at is not null)
		  and (d.project_id = $2 or d.project_id in (select pr.project_id from project_requests pr where pr.request_id = $2))
		  and (d.author_member_id = $1::uuid or d.author_group_id in (select member_groups($1::uuid))
		       or exists (select 1 from stakeholders sh join stakeholder_roles sr on sr.tenant_id = sh.tenant_id and sr.id = sh.role_id and sr.key = 'doc_approver'
		         where sh.element_id = d.kb_page_id and (sh.member_id = $1::uuid or sh.group_id in (select member_groups($1::uuid)))))
		order by ph.ordinal nulls last, de.number`, actor.MemberID, requestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d DocAsk
		if err := rows.Scan(&d.Name, &d.Project, &d.Phase, &d.Status, &d.Author, &d.Approver, &d.PageKey, &d.PageState, &d.PageCategory); err != nil {
			return nil, err
		}
		if !d.Author {
			d.PageKey = "" // la pagina si apre dal portale solo a chi la scrive
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// defaultAskTexts: che cosa serve dal richiedente nel passo che viene, quando nessun documento lo dice (B1).
var defaultAskTexts = map[string]string{
	"Triage":           "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Valutazione":      "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Stima di massima": "Per ora niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Prioritizzazione": "Niente da fare da parte tua: se servono chiarimenti ti scriviamo qui e ti arriva una notifica.",
	"Approvazione":     "Niente da fare da parte tua, salvo che tu sia lo sponsor: in quel caso ti arriva la decisione da prendere.",
	"Pianificazione":   "Per ora niente: se serve un tuo documento o una tua firma ti scriviamo qui e ti arriva una notifica; il resto lo organizziamo noi.",
	"In esecuzione":    "Per ora niente: se serve un tuo documento o una tua firma ti scriviamo qui e ti arriva una notifica; il resto lo fanno i team.",
}

// askTextsWithDocs: gli stessi passi quando la sezione «Cosa ti chiederemo» c'è davvero (ci sono documenti da scrivere
// o da approvare): solo allora si rimanda a lei (N10).
var askTextsWithDocs = map[string]string{
	"Pianificazione": "Se serve un tuo documento o una tua firma, lo trovi sotto «Cosa ti chiederemo»; il resto lo organizziamo noi.",
	"In esecuzione":  "Se serve un tuo documento o una tua firma, lo trovi sotto «Cosa ti chiederemo»; il resto lo fanno i team.",
}

// nextAsk dice che cosa serve da chi guarda: prima i documenti del piano che gli toccano (con la fase), poi il
// testo della fase che viene. Una richiesta conclusa non chiede niente.
func nextAsk(ps *PortalSettings, main []string, cur int, desc map[string]string, asks []DocAsk, category string, draft, readOnly bool) string {
	if category == "done" || category == "cancelled" {
		return ""
	}
	var open []string
	for _, a := range asks {
		if a.Status == "accepted" {
			continue
		}
		verb := "approvare"
		if a.Author {
			verb = "scrivere"
		}
		line := verb + " «" + a.Name + "»"
		if a.Phase != "" {
			line += " nella fase «" + a.Phase + "»"
		}
		open = append(open, line)
	}
	if len(open) > 0 {
		shown := open
		if len(shown) > 2 {
			shown = shown[:2]
		}
		text := "Ti chiederemo di " + strings.Join(shown, " e di ")
		if len(open) > len(shown) {
			text += " e altro: l'elenco è sotto «Cosa ti chiederemo»"
		}
		return text + "."
	}
	// Una bozza: serve che chi l'ha aperta la completi e la invii (N8); chi la legge soltanto non ha niente da fare.
	if draft {
		if readOnly {
			return "Niente da fare da parte tua: la completa e la invia chi l'ha aperta."
		}
		return "Completala e inviala."
	}
	if cur >= 0 && cur+1 < len(main) {
		if len(asks) > 0 {
			if t := askTextsWithDocs[main[cur+1]]; t != "" {
				return t
			}
		}
		if t := defaultAskTexts[main[cur+1]]; t != "" {
			return t
		}
	}
	return "Per ora non devi fare niente: se servono chiarimenti ti scriviamo qui e ti arriva una notifica."
}

// lastReturn legge l'ultimo passaggio di fase dalla storia: se ha un commento e non l'ha fatto chi guarda,
// il portale lo mostra («Perché è tornata da te», la motivazione della respinta).
func lastReturn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*ReturnNote, error) {
	var n ReturnNote
	var actorID string
	err := tx.QueryRow(ctx, `select coalesce(a.added->>'comment', ''), coalesce(a.removed->>'name', ''), coalesce(a.added->>'name', ''),
		coalesce(m.display_name, ''), a.created_at, coalesce(a.actor_id::text, '')
		from activities a left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
		where a.element_id = $1 and a.kind = 'state' order by a.created_at desc, a.id desc limit 1`, el.ID).
		Scan(&n.Comment, &n.From, &n.To, &n.By, &n.At, &actorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.Comment = strings.TrimSpace(n.Comment)
	if n.Comment == "" || n.To != el.State || (actorID != "" && actorID == actor.MemberID) {
		return nil, nil
	}
	n.Kind = "outcome"
	if el.StateCategory == "todo" && n.From != "" {
		n.Kind = "back"
	}
	return &n, nil
}

// entryForType: la voce del catalogo con cui si modifica una richiesta di quel tipo (la prima che la persona usa).
func (s *Service) entryForType(ctx context.Context, tx pgx.Tx, actor engine.Actor, typeKey string) (*Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		e := &entries[i]
		if e.Type != typeKey || !e.Active {
			continue
		}
		if e.GroupID != "" {
			ok, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		return e, nil
	}
	return nil, nil
}

// canEditFromPortal: la richiesta non è ancora stata presa in carico: è nella bozza (prima fase del percorso) o
// inviata (seconda fase, ancora «da fare») e chi guarda l'ha aperta (o scrive gli elementi). Inviata si corregge con
// lo stesso modulo (C15, «Correggi»): chi la segue riceve l'avviso. Dalla presa in carico in poi si segnala una correzione.
// sent dice che la richiesta è già stata inviata.
func (s *Service) canEditFromPortal(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (ok, sent bool, err error) {
	if el.StateCategory != "todo" {
		return false, false, nil
	}
	if !actor.Has(rbac.ElementWrite) && (el.ReporterID == nil || *el.ReporterID != actor.MemberID) {
		return false, false, nil
	}
	phases, _, err := s.eng.Phases(ctx, tx, el)
	if err != nil {
		return false, false, err
	}
	n := 0
	for _, p := range phases {
		if p.OffPath {
			continue
		}
		if p.Name == el.State {
			if n == 1 {
				// Inviata: la correzione dal modulo vale se l'organizzazione non blocca il richiedente dopo la bozza
				// (blocco di fase «richiedente»); altrimenti resta «Segnala una correzione».
				var ve *engine.ValidationError
				if err := s.eng.CheckRequesterLock(ctx, tx, actor, el); errors.As(err, &ve) {
					return false, false, nil
				} else if err != nil {
					return false, false, err
				}
			}
			return n <= 1, n == 1, nil
		}
		n++
	}
	return false, false, nil
}

// portalEdit prepara la richiesta in bozza per il modulo del portale: titolo, descrizione, dati della
// domanda, campi del modulo e sponsor, negli stessi formati della bozza del wizard.
func (s *Service) portalEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*PortalEdit, error) {
	ok, sent, err := s.canEditFromPortal(ctx, tx, actor, el)
	if err != nil || !ok {
		return nil, err
	}
	entry, err := s.entryForType(ctx, tx, actor, el.TypeKey)
	if err != nil || entry == nil {
		return nil, err
	}
	pt := entry.portalType()
	data := map[string]any{"description": el.BodyText}
	if el.TypeKey == requestType {
		var unit, driver *string
		var mandatory bool
		var deadline, desired *time.Time
		err := tx.QueryRow(ctx, `select requesting_unit_id::text, driver, is_mandatory, regulatory_deadline, desired_date
			from ext_demand where element_id = $1`, el.ID).Scan(&unit, &driver, &mandatory, &deadline, &desired)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		set := func(k string, v any) {
			if slices.Contains(pt.Standard, k) {
				data[k] = v
			}
		}
		if unit != nil {
			set("requesting_unit_id", *unit)
		}
		if driver != nil {
			set("driver", *driver)
		}
		set("is_mandatory", mandatory)
		if deadline != nil {
			set("regulatory_deadline", deadline.Format(time.DateOnly))
		}
		if desired != nil {
			set("desired_date", desired.Format(time.DateOnly))
		}
	}
	fields := map[string]any{}
	for _, k := range pt.Fields {
		if v, ok := el.Fields[k]; ok && v != nil {
			fields[k] = v
		}
	}
	data["fields"] = fields
	out := &PortalEdit{Entry: entry.Key, Title: el.Title, Data: data, Version: el.Version, Sent: sent}
	if entry.Form.Sponsor.Mode == "requester" {
		var id, name string
		err := tx.QueryRow(ctx, `select m.id::text, m.display_name from stakeholders sh
			join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
			join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
			where sh.element_id = $1 order by m.display_name limit 1`, el.ID).Scan(&id, &name)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if id != "" {
			data["sponsor_id"], out.SponsorName = id, name
		}
	}
	return out, nil
}

// PortalEditInput è la richiesta modificata dal modulo del portale.
type PortalEditInput struct {
	Title   string         `json:"title"`
	Data    map[string]any `json:"data"`
	Version int            `json:"version"`
}

// UpdatePortalRequest salva le modifiche del richiedente alla sua richiesta in bozza (verifica di usabilità
// B4): gli stessi controlli dell'invio dal portale (campi del modulo, obbligatori visibili), poi titolo,
// descrizione, campi, dati della domanda e sponsor. Inviarla resta un passaggio a parte.
func (s *Service) UpdatePortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PortalEditInput) (*engine.Element, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	var mine bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from elements e where e.id = $2 and `+mineSQL+`)`, actor.MemberID, el.ID).Scan(&mine); err != nil {
		return nil, err
	}
	if !mine {
		return nil, engine.ErrNotFound
	}
	canEdit, wasSent, err := s.canEditFromPortal(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if !canEdit {
		return nil, engine.InvalidCode("validation.portal.edit_not_draft", "state", "la richiesta si modifica dal portale solo finché non è presa in carico")
	}
	entry, err := s.entryForType(ctx, tx, actor, el.TypeKey)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, engine.InvalidCode("validation.report.portal_type_gone", "type", "tipo di richiesta non più disponibile nel portale")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	if raw, _ := json.Marshal(in.Data); len(raw) > maxDraftBytes {
		return nil, engine.InvalidCode("validation.report.portal_draft_too_big", "data", "richiesta troppo grande")
	}
	d := Draft{Entry: entry.Key, Type: entry.Type, Title: title, Data: in.Data}
	fields, err := s.checkEntryData(ctx, tx, entry, d)
	if err != nil {
		return nil, err
	}
	// I campi del modulo svuotati (o nascosti dalla condizione) si tolgono anche dalla richiesta.
	pt := entry.portalType()
	for _, k := range pt.Fields {
		if _, ok := fields[k]; !ok {
			if v, had := el.Fields[k]; had && v != nil {
				fields[k] = nil
			}
		}
	}
	desc, _ := in.Data["description"].(string)
	version := in.Version
	if version == 0 {
		version = el.Version
	}
	if _, err := s.eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: version, Title: &title, BodyText: &desc, Fields: fields}); err != nil {
		return nil, err
	}
	if el.TypeKey == requestType && len(pt.Standard) > 0 {
		if err := writePortalDemand(ctx, tx, el.ID, pt.Standard, in.Data); err != nil {
			return nil, err
		}
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, in.Data); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "portal.edit", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"entry": entry.Key}}); err != nil {
		return nil, err
	}
	// Corretta dopo l'invio: chi la segue lo sa subito (C15), senza dover rileggere tutta la richiesta.
	if wasSent {
		_, members, groups, err := deciders(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups,
			Payload: map[string]any{"event": "request_corrected"}}); err != nil {
			return nil, err
		}
	}
	return s.eng.Get(ctx, tx, actor, el.ID)
}

// writePortalDemand aggiorna i dati della domanda che il modulo chiede: quelli vuoti si svuotano.
func writePortalDemand(ctx context.Context, tx pgx.Tx, elementID string, keys []string, data map[string]any) error {
	str := func(k string) *string {
		if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
			v = strings.TrimSpace(v)
			return &v
		}
		return nil
	}
	day := func(k string) (*string, error) {
		v := str(k)
		if v == nil {
			return nil, nil
		}
		if _, err := time.Parse(time.DateOnly, *v); err != nil {
			return nil, engine.InvalidCode("validation.date_invalid", k, "data non valida")
		}
		return v, nil
	}
	unit := str("requesting_unit_id")
	if unit != nil && !uuidOK(*unit) {
		return engine.NotFound("requesting_unit_id", "", "unità richiedente inesistente")
	}
	driver := str("driver")
	if driver != nil && driverLabel[*driver] == "" {
		return engine.InvalidValue("driver", "valore non ammesso (strategic, regulatory, operational, efficiency, risk)")
	}
	mandatory, _ := data["is_mandatory"].(bool)
	deadline, err := day("regulatory_deadline")
	if err != nil {
		return err
	}
	desired, err := day("desired_date")
	if err != nil {
		return err
	}
	if !mandatory {
		deadline = nil
	}
	has := func(k string) bool { return slices.Contains(keys, k) }
	_, err = tx.Exec(ctx, `update ext_demand set
		requesting_unit_id  = case when $2 then $3::uuid else requesting_unit_id end,
		driver              = case when $4 then $5 else driver end,
		is_mandatory        = case when $6 then $7 else is_mandatory end,
		regulatory_deadline = case when $8 then $9::date else regulatory_deadline end,
		desired_date        = case when $10 then $11::date else desired_date end
		where element_id = $1`, elementID,
		has("requesting_unit_id"), unit, has("driver"), driver, has("is_mandatory"), mandatory,
		has("regulatory_deadline") || has("is_mandatory"), deadline, has("desired_date"), desired)
	if err != nil && strings.Contains(err.Error(), "requesting_unit") {
		return engine.NotFound("requesting_unit_id", "", "unità richiedente inesistente")
	}
	return err
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if len(r) > 1 && r[1] >= 'A' && r[1] <= 'Z' { // sigle (DORA…)
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func (s *Service) standardValues(ctx context.Context, tx pgx.Tx, elementID string, keys []string, out *[]LabelValue) error {
	var unit, driver *string
	var mandatory bool
	var deadline, desired *time.Time
	err := tx.QueryRow(ctx, `select u.name, d.driver, d.is_mandatory, d.regulatory_deadline, d.desired_date
		from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
		where d.element_id = $1`, elementID).Scan(&unit, &driver, &mandatory, &deadline, &desired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range StandardFields {
		if !slices.Contains(keys, f.Key) {
			continue
		}
		v := ""
		switch f.Key {
		case "requesting_unit_id":
			if unit != nil {
				v = *unit
			}
		case "driver":
			if driver != nil {
				v = driverLabel[*driver]
			}
		case "is_mandatory":
			if mandatory {
				v = "Sì"
			}
		case "regulatory_deadline":
			if deadline != nil {
				v = it(*deadline)
			}
		case "desired_date":
			if desired != nil {
				v = it(*desired)
			}
		}
		if v != "" {
			*out = append(*out, LabelValue{Label: f.Label, Value: v})
		}
	}
	return nil
}

// fieldText rende leggibile il valore di un campo personalizzato.
func fieldText(f engine.FieldView) string {
	label := func(v any) string {
		s, _ := v.(string)
		for _, o := range f.Options {
			if o.ID == s || o.Name == s {
				return o.Name
			}
		}
		if l, ok := f.Labels[s]; ok {
			return l.Label
		}
		switch x := v.(type) {
		case bool:
			if x {
				return "Sì"
			}
			return "No"
		case float64:
			b, _ := json.Marshal(x)
			return string(b)
		case string:
			if t, err := time.Parse(time.DateOnly, x); err == nil {
				return it(t)
			}
			return x
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	if list, ok := f.Value.([]any); ok {
		parts := make([]string, 0, len(list))
		for _, v := range list {
			parts = append(parts, label(v))
		}
		return strings.Join(parts, ", ")
	}
	return label(f.Value)
}

// ---------------------------------------------------------------------------
// Bozze del modulo guidato

func (s *Service) drafts(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Draft, error) {
	rows, err := tx.Query(ctx, `select id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts
		where member_id = $1 order by updated_at desc limit 50`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scanDraft)
	if err != nil {
		return nil, err
	}
	return s.withDraftFiles(ctx, tx, out)
}

// withDraftFiles aggiunge a ogni bozza i suoi allegati.
func (s *Service) withDraftFiles(ctx context.Context, tx pgx.Tx, ds []Draft) ([]Draft, error) {
	ids := make([]string, len(ds))
	for i, d := range ds {
		ids[i] = d.ID
	}
	files, err := s.draftFiles(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	for i := range ds {
		if ds[i].Files = files[ds[i].ID]; ds[i].Files == nil {
			ds[i].Files = []DraftFile{}
		}
	}
	return ds, nil
}

func scanDraft(r pgx.CollectableRow) (Draft, error) {
	var d Draft
	var raw []byte
	err := r.Scan(&d.ID, &d.Entry, &d.Type, &d.Title, &raw, &d.Step, &d.CreatedAt, &d.UpdatedAt)
	d.Data = map[string]any{}
	if err == nil && len(raw) > 0 {
		err = json.Unmarshal(raw, &d.Data)
	}
	return d, err
}

type DraftInput struct {
	Entry string         `json:"entry"`
	Type  string         `json:"type"`
	Title string         `json:"title"`
	Data  map[string]any `json:"data"`
	Step  int            `json:"step"`
}

const maxDraftBytes = 64 << 10

// SaveDraft crea (id vuoto) o aggiorna una bozza del membro.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DraftInput) (*Draft, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	if in.Entry == "" {
		in.Entry = in.Type
	}
	entry, _, err := s.entryFor(ctx, tx, actor, in.Entry)
	if err != nil {
		return nil, err
	}
	if entry == nil || (in.Type != "" && in.Type != entry.Type) {
		return nil, engine.InvalidCode("validation.report.portal_type_unavailable", "type", "tipo di richiesta non disponibile nel portale")
	}
	in.Type = entry.Type
	if len(in.Title) > 500 {
		return nil, engine.TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	if in.Step < 0 || in.Step > 20 {
		in.Step = 0
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	raw, _ := json.Marshal(in.Data)
	if len(raw) > maxDraftBytes {
		return nil, engine.InvalidCode("validation.report.portal_draft_too_big", "data", "bozza troppo grande")
	}
	// Senza id nasce una bozza nuova, anche se la persona ne ha già una della stessa voce: il portale
	// chiede prima se riprenderla (migrazione 0200).
	if id == "" {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from portal_drafts where member_id = $1`, actor.MemberID).Scan(&n); err != nil {
			return nil, err
		}
		if n >= 50 {
			return nil, engine.InvalidCode("validation.report.portal_drafts_limit", "drafts", "hai già 50 bozze: inviane o eliminane qualcuna")
		}
		id = db.NewID()
		if _, err := tx.Exec(ctx, `insert into portal_drafts (tenant_id, id, member_id, entry_key, type_key, title, data, step) values (app_tenant(), $1, $2, $3, $4, $5, $6, $7)`,
			id, actor.MemberID, in.Entry, in.Type, strings.TrimSpace(in.Title), raw, in.Step); err != nil {
			return nil, err
		}
	} else {
		if !uuidOK(id) {
			return nil, engine.ErrNotFound
		}
		tag, err := tx.Exec(ctx, `update portal_drafts set entry_key = $3, type_key = $4, title = $5, data = $6, step = $7, updated_at = now()
			where id = $1 and member_id = $2`, id, actor.MemberID, in.Entry, in.Type, strings.TrimSpace(in.Title), raw, in.Step)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, engine.ErrNotFound
		}
	}
	rows, err := tx.Query(ctx, `select id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts where id = $1`, id)
	if err != nil {
		return nil, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDraft)
	if err != nil {
		return nil, err
	}
	withFiles, err := s.withDraftFiles(ctx, tx, []Draft{d})
	if err != nil {
		return nil, err
	}
	return &withFiles[0], nil
}

// DeleteDraft elimina una bozza del membro.
func (s *Service) DeleteDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !canPortal(actor) {
		return engine.ErrForbidden
	}
	if !uuidOK(id) {
		return engine.ErrNotFound
	}
	tag, err := tx.Exec(ctx, `delete from portal_drafts where id = $1 and member_id = $2`, id, actor.MemberID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return engine.ErrNotFound
	}
	return nil
}

// SubmitDraft trasforma la bozza in richiesta e la invia (primo passaggio disponibile
// verso una fase non annullata). Se un gate lo impedisce, nulla si salva e la bozza resta.
func (s *Service) SubmitDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, dm *demand.Service, id string) (*engine.Element, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	if !uuidOK(id) {
		return nil, engine.ErrNotFound
	}
	rows, err := tx.Query(ctx, `select id, entry_key, type_key, title, data, step, created_at, updated_at from portal_drafts
		where id = $1 and member_id = $2 for update`, id, actor.MemberID)
	if err != nil {
		return nil, err
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDraft)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	entry, _, err := s.entryFor(ctx, tx, actor, d.Entry)
	if err != nil {
		return nil, err
	}
	if entry == nil || entry.Type != d.Type {
		return nil, engine.InvalidCode("validation.report.portal_type_gone", "type", "tipo di richiesta non più disponibile nel portale")
	}
	if strings.TrimSpace(d.Title) == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	desc, _ := d.Data["description"].(string)
	pt := entry.portalType()
	fields, err := s.checkEntryData(ctx, tx, entry, d)
	if err != nil {
		return nil, err
	}
	// Descrizione e unità richiedente: obbligatorie all'invio se il processo in vigore le chiede (organizzazioni nuove).
	need, err := s.eng.FactsRequiredOnSend(ctx, tx, d.Type)
	if err != nil {
		return nil, err
	}
	if need["descrizione"] && strings.TrimSpace(desc) == "" {
		return nil, engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": entryDescLabel(entry)}, "il campo «%s» è obbligatorio", entryDescLabel(entry))
	}
	if unit, _ := d.Data["requesting_unit_id"].(string); need["unita"] && slices.Contains(pt.Standard, "requesting_unit_id") && strings.TrimSpace(unit) == "" {
		return nil, engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": "Unità richiedente"}, "il campo «%s» è obbligatorio", "Unità richiedente")
	}
	var el *engine.Element
	if d.Type == requestType {
		if dm == nil {
			return nil, errors.New("modulo demand non disponibile")
		}
		// Campagna aperta: il gruppo della persona invitata precompila il campo, la richiesta entra nella campagna.
		if fields, err = demand.CampaignPrefill(ctx, tx, actor.MemberID, fields); err != nil {
			return nil, err
		}
		in := demand.NewRequest{Title: d.Title, Description: desc, Fields: fields}
		str := func(k string) *string {
			if !slices.Contains(pt.Standard, k) {
				return nil
			}
			if v, ok := d.Data[k].(string); ok && strings.TrimSpace(v) != "" {
				v = strings.TrimSpace(v)
				return &v
			}
			return nil
		}
		in.RequestingUnitID = str("requesting_unit_id")
		in.Driver = str("driver")
		in.RegulatoryDeadline = str("regulatory_deadline")
		in.DesiredDate = str("desired_date")
		if slices.Contains(pt.Standard, "is_mandatory") {
			if b, ok := d.Data["is_mandatory"].(bool); ok && b {
				in.IsMandatory = &b
			}
		}
		if el, err = dm.Create(ctx, tx, actor, in); err != nil {
			return nil, err
		}
		if err := demand.AttachToOpenCampaign(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	} else {
		var space string
		err := tx.QueryRow(ctx, `select s.key from spaces s join space_types st on st.tenant_id = s.tenant_id and st.space_id = s.id
			join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
			where t.key = $1 and not s.archived order by s.created_at limit 1`, d.Type).Scan(&space)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidParams("validation.report.portal_type_no_space", "type", map[string]any{"type": d.Type}, "nessuno spazio accoglie il tipo «%s»", d.Type)
		}
		if err != nil {
			return nil, err
		}
		if el, err = s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: space, TypeKey: d.Type, Title: d.Title, BodyText: desc, Fields: fields}); err != nil {
			return nil, err
		}
	}
	// Invio: il primo passaggio disponibile verso una fase non annullata.
	if el.StateCategory == "todo" {
		trs, err := s.eng.Available(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		phases, _, err := s.eng.Phases(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		cat := map[string]string{}
		for _, p := range phases {
			cat[p.Name] = p.Category
		}
		for _, t := range trs {
			if cat[t.To] == "cancelled" || t.CommentRequired {
				continue
			}
			if el, err = s.eng.Transition(ctx, tx, actor, el.ID, t.To, "", engine.TransitionOpts{}); err != nil {
				return nil, err
			}
			break
		}
	}
	if err := attachDraftFiles(ctx, tx, actor, id, el.ID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `delete from portal_drafts where id = $1`, id); err != nil {
		return nil, err
	}
	if err := s.route(ctx, tx, actor, el, entry.Form.Routes); err != nil {
		return nil, err
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, d.Data); err != nil {
		return nil, err
	}
	return el, audit.Append(ctx, tx, audit.Event{Action: "portal.submit", EntityType: d.Type, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"entry": entry.Key}})
}

// SimilarRequest è una richiesta già aperta che somiglia a quella che si sta scrivendo.
type SimilarRequest struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Phase string `json:"phase"`
	Mine  bool   `json:"mine"`
}

// Similar cerca, tra le richieste aperte che la persona può leggere, quelle con parole in comune con il titolo
// (almeno due, o l'unica se il titolo è di una parola): serve al riquadro «Richieste simili già aperte» mentre si
// scrive, per aggiungere un commento invece di duplicare.
func (s *Service) Similar(ctx context.Context, tx pgx.Tx, actor engine.Actor, text string) ([]SimilarRequest, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	seen := map[string]bool{}
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) >= 4 && !seen[w] {
			seen[w] = true
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return []SimilarRequest{}, nil
	}
	if len(words) > 8 {
		words = words[:8]
	}
	need := min(2, len(words))
	rows, err := tx.Query(ctx, `
		select coalesce(e.ref, ''), e.title, coalesce(o.name, ''), `+mineSQL+`
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.portal_enabled
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
		  and (`+mineSQL+` or $4::boolean)
		  and (select count(*) from unnest($2::text[]) w where position(w in lower(e.title)) > 0) >= $3
		order by (select count(*) from unnest($2::text[]) w where position(w in lower(e.title)) > 0) desc, e.updated_at desc
		limit 5`, actor.MemberID, words, need, actor.Has(rbac.ElementRead))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SimilarRequest])
}

// unitsFor: le unità richiedenti e quella della persona. La radice dell'albero (l'azienda intera) non è un'unità
// richiedente: si esclude se ha unità sotto.
func (s *Service) unitsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]NamedField, string, error) {
	// Nell'elenco non entrano i centri di costo né l'azienda intera (la radice, o una società quando ci sono reparti
	// veri): chi chiede indica l'unità che ha il bisogno.
	rows, err := tx.Query(ctx, `select u.id::text, u.name from org_units u
		where not u.archived and u.kind <> 'cost_center'
		  and not (u.parent_id is null and exists (select 1 from org_units c where c.parent_id = u.id and not c.archived))
		  and not (u.kind = 'legal_entity' and exists (select 1 from org_units c where not c.archived and c.kind in ('business_unit', 'department')))
		order by u.name`)
	if err != nil {
		return nil, "", err
	}
	units, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NamedField])
	if err != nil {
		return nil, "", err
	}
	if units == nil {
		units = []NamedField{}
	}
	mine := ""
	if actor.MemberID != "" {
		err = tx.QueryRow(ctx, `select m.org_unit_id::text from org_unit_members m
			join org_units u on u.tenant_id = m.tenant_id and u.id = m.org_unit_id and not u.archived and u.kind <> 'cost_center'
			where m.member_id = $1 and not (u.parent_id is null and exists (select 1 from org_units c where c.parent_id = u.id and not c.archived))
			  and not (u.kind = 'legal_entity' and exists (select 1 from org_units c where not c.archived and c.kind in ('business_unit', 'department')))
			order by (m.role = 'manager') desc, m.created_at limit 1`, actor.MemberID).Scan(&mine)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", err
		}
		// Senza un'appartenenza, l'unità che dirige (se è una sola) è quella giusta.
		if mine == "" {
			var n int
			var id string
			if err := tx.QueryRow(ctx, `select count(*), coalesce(min(u.id::text), '') from org_units u where u.manager_id = $1 and not u.archived and u.kind <> 'cost_center'`, actor.MemberID).Scan(&n, &id); err != nil {
				return nil, "", err
			}
			if n == 1 && slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == id }) {
				mine = id
			}
		}
		// Altrimenti l'unità della sua ultima richiesta: chi chiede lo fa quasi sempre per la stessa.
		if mine == "" {
			var id string
			err := tx.QueryRow(ctx, `select d.requesting_unit_id::text from ext_demand d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
				where e.reporter_id = $1 and e.deleted_at is null and d.requesting_unit_id is not null order by e.created_at desc limit 1`, actor.MemberID).Scan(&id)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, "", err
			}
			if slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == id }) {
				mine = id
			}
		}
	}
	return units, mine, nil
}
