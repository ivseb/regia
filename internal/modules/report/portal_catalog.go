package report

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/sqlval"
)

import (
	"errors"
	"fmt"
	"regia/internal/modules/demand"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"strings"
	"unicode"
)

// Catalogo del portale. Ogni voce è una carta che il richiedente sceglie e
// crea un elemento di un tipo con il suo modulo: passi, campi scelti tra quelli del tipo (con etichetta, aiuto,
// obbligo e condizione di visibilità per voce) e regole di instradamento «se… allora assegna…».
// Senza voci salvate il catalogo è quello di prima: una voce per ogni tipo esposto, con il modulo di sempre.
// Il modulo si modifica in una bozza e si pubblica; nome, attivazione, gruppo e ordine valgono subito.

// FormField è un campo del modulo: uno del tipo (key) o un dato della domanda (std). Le parti vuote seguono il campo.
type FormField struct {
	Key         string `json:"key"`
	Std         bool   `json:"std,omitempty"`
	Label       string `json:"label,omitempty"`
	Help        string `json:"help,omitempty"`
	Required    bool   `json:"required,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
}

// FormStep è un passo del wizard. Preset «context» o «details»: il titolo vuoto prende quello di prodotto.
type FormStep struct {
	Preset string      `json:"preset,omitempty"`
	Title  string      `json:"title,omitempty"`
	Intro  string      `json:"intro,omitempty"`
	Fields []FormField `json:"fields"`
}

// Route: «se [when] allora assegna il ruolo a un team (il suo referente) o a un gruppo, con priorità ed etichetta».
type Route struct {
	When     string `json:"when,omitempty"`
	Role     string `json:"role,omitempty"`
	TeamID   string `json:"team_id,omitempty"`
	GroupID  string `json:"group_id,omitempty"`
	Priority string `json:"priority,omitempty"` // low | medium | high
	Label    string `json:"label,omitempty"`
}

type EntryForm struct {
	Intro      string     `json:"intro,omitempty"`
	TitleLabel string     `json:"title_label,omitempty"`
	DescLabel  string     `json:"desc_label,omitempty"`
	Steps      []FormStep `json:"steps"`
	Routes     []Route    `json:"routes"`
	// Sponsor: chi è lo sponsor delle richieste della voce.
	Sponsor SponsorRule `json:"sponsor"`
}

// SponsorRule dice chi indica lo sponsor: il richiedente nel modulo (requester), il responsabile
// dell'unità richiedente (unit_manager), una persona fissa (member) o, vuoto, il demand manager dopo.
type SponsorRule struct {
	Mode     string `json:"mode,omitempty"`
	MemberID string `json:"member_id,omitempty"`
}

type Entry struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Icon        string     `json:"icon"`
	Type        string     `json:"type"`
	Position    int        `json:"position"`
	Active      bool       `json:"active"`
	GroupID     string     `json:"group_id"`
	Form        EntryForm  `json:"form"`
	Draft       *EntryForm `json:"draft"`
	PublishedAt *time.Time `json:"published_at"`
	// PublishedBy: il nome di chi ha pubblicato il modulo online; vuoto se non si sa.
	PublishedBy string `json:"published_by"`
	// CanEdit: l'attore può modificare questa voce (portfolio.admin o responsabile della voce).
	CanEdit bool `json:"can_edit"`
}

const maxSteps, maxRoutes = 8, 20

var priorityTags = map[string]string{"low": "Priorità bassa", "medium": "Priorità media", "high": "Priorità alta"}

func normalizeForm(f *EntryForm) {
	if f.Steps == nil {
		f.Steps = []FormStep{}
	}
	for i := range f.Steps {
		if f.Steps[i].Fields == nil {
			f.Steps[i].Fields = []FormField{}
		}
	}
	if f.Routes == nil {
		f.Routes = []Route{}
	}
}

// defaultForm è il modulo di sempre: «Tempi e contesto» con i dati della domanda e «Altri dettagli» con i campi.
func defaultForm(pt PortalType) EntryForm {
	f := EntryForm{Steps: []FormStep{}, Routes: []Route{}}
	if len(pt.Standard) > 0 {
		st := FormStep{Preset: "context", Fields: []FormField{}}
		for _, k := range pt.Standard {
			st.Fields = append(st.Fields, FormField{Key: k, Std: true})
		}
		f.Steps = append(f.Steps, st)
	}
	if len(pt.Fields) > 0 {
		st := FormStep{Preset: "details", Fields: []FormField{}}
		for _, k := range pt.Fields {
			st.Fields = append(st.Fields, FormField{Key: k})
		}
		f.Steps = append(f.Steps, st)
	}
	return f
}

// portalType: i campi e i dati della domanda che il modulo pubblicato chiede.
func (e *Entry) portalType() PortalType {
	pt := PortalType{Type: e.Type, Label: e.Label, Description: e.Description, Fields: []string{}, Standard: []string{}}
	for _, st := range e.Form.Steps {
		for _, f := range st.Fields {
			if f.Std {
				pt.Standard = append(pt.Standard, f.Key)
			} else {
				pt.Fields = append(pt.Fields, f.Key)
			}
		}
	}
	return pt
}

func (s *Service) storedEntries(ctx context.Context, tx pgx.Tx) ([]Entry, bool, error) {
	rows, err := portalsql.New(tx).StoredEntries(ctx)
	if err != nil {
		return nil, false, err
	}
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e, err := storedEntry(r)
		if err != nil {
			return nil, false, err
		}
		out = append(out, e)
	}
	return out, len(out) > 0, nil
}

// storedEntry legge il modulo pubblicato e la bozza (jsonb) di una voce salvata.
func storedEntry(r portalsql.StoredEntriesRow) (Entry, error) {
	e := Entry{ID: r.ID, Key: r.Key, Label: r.Label, Description: r.Description, Category: r.Category, Icon: r.Icon, Type: r.TypeKey,
		Position: r.Position, Active: r.Active, GroupID: sqlval.Deref(r.GroupID), PublishedAt: r.PublishedAt, PublishedBy: sqlval.Deref(r.PublishedBy)}
	if len(r.Form) > 0 {
		if err := json.Unmarshal(r.Form, &e.Form); err != nil {
			return e, err
		}
	}
	normalizeForm(&e.Form)
	if len(r.Draft) > 0 && string(r.Draft) != "null" {
		d := EntryForm{}
		if err := json.Unmarshal(r.Draft, &d); err != nil {
			return e, err
		}
		normalizeForm(&d)
		e.Draft = &d
	}
	return e, nil
}

// loadPortal: la configurazione del portale con i tipi delle voci e il catalogo (salvato, o quello di sempre).
func (s *Service) loadPortal(ctx context.Context, tx pgx.Tx) (*PortalSettings, []Entry, error) {
	ps, err := s.loadPortalSettings(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	entries, stored, err := s.storedEntries(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	if !stored {
		for i, t := range ps.Types {
			entries = append(entries, Entry{Key: t.Type, Label: t.Label, Description: t.Description, Icon: "doc", Type: t.Type,
				Position: i, Active: true, Form: defaultForm(t)})
		}
		return ps, entries, nil
	}
	for i := range entries {
		e := &entries[i]
		pt := e.portalType()
		j := slices.IndexFunc(ps.Types, func(t PortalType) bool { return t.Type == e.Type })
		if j < 0 {
			ps.Types = append(ps.Types, pt)
			continue
		}
		for _, k := range pt.Fields {
			if !slices.Contains(ps.Types[j].Fields, k) {
				ps.Types[j].Fields = append(ps.Types[j].Fields, k)
			}
		}
		for _, k := range pt.Standard {
			if !slices.Contains(ps.Types[j].Standard, k) {
				ps.Types[j].Standard = append(ps.Types[j].Standard, k)
			}
		}
	}
	return ps, entries, nil
}

// entryFor trova la voce attiva e visibile alla persona (nil se non c'è).
func (s *Service) entryFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, []Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	for i := range entries {
		e := &entries[i]
		if e.Key != key || !e.Active {
			continue
		}
		if e.GroupID != "" {
			ok, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil || !ok {
				return nil, entries, err
			}
		}
		return e, entries, nil
	}
	return nil, entries, nil
}

func (s *Service) inGroup(ctx context.Context, tx pgx.Tx, actor engine.Actor, groupID string) (bool, error) {
	return portalsql.New(tx).InGroup(ctx, portalsql.InGroupParams{GroupID: groupID, MemberID: actor.MemberID})
}

// ---------------------------------------------------------------------------
// Vista del richiedente

// StepField è un campo di un passo come lo vede il richiedente. Etichetta vuota per un dato della domanda: vale quella di prodotto.
type StepField struct {
	Key         string `json:"key"`
	Std         bool   `json:"std,omitempty"`
	Label       string `json:"label"`
	Help        string `json:"help,omitempty"`
	Required    bool   `json:"required,omitempty"`
	VisibleWhen string `json:"visible_when,omitempty"`
}

type StepView struct {
	Preset string      `json:"preset,omitempty"`
	Title  string      `json:"title,omitempty"`
	Intro  string      `json:"intro,omitempty"`
	Fields []StepField `json:"fields"`
}

// EntryView è una voce con il modulo risolto: i campi del tipo con etichetta, aiuto, obbligo e condizione della voce.
type EntryView struct {
	Key         string             `json:"key"`
	Label       string             `json:"label"`
	Description string             `json:"description"`
	Category    string             `json:"category"`
	Icon        string             `json:"icon"`
	Type        string             `json:"type"`
	Intro       string             `json:"intro,omitempty"`
	TitleLabel  string             `json:"title_label,omitempty"`
	DescLabel   string             `json:"desc_label,omitempty"`
	Steps       []StepView         `json:"steps"`
	Fields      []engine.FieldView `json:"fields"`
	// DescRequired: la descrizione del bisogno è obbligatoria all'invio (il processo in vigore la chiede).
	DescRequired bool `json:"desc_required,omitempty"`
	// Sponsor: «requester» se il modulo chiede al richiedente chi è lo sponsor; SponsorText dice, negli
	// altri casi, chi lo indicherà.
	Sponsor     string `json:"sponsor,omitempty"`
	SponsorText string `json:"sponsor_text,omitempty"`
}

func (s *Service) entryView(ctx context.Context, tx pgx.Tx, e Entry, f EntryForm) (*EntryView, error) {
	v := &EntryView{Key: e.Key, Label: e.Label, Description: e.Description, Category: e.Category, Icon: e.Icon, Type: e.Type,
		Intro: f.Intro, TitleLabel: f.TitleLabel, DescLabel: f.DescLabel, Steps: []StepView{}, Fields: []engine.FieldView{},
		Sponsor: f.Sponsor.Mode, SponsorText: sponsorText(f.Sponsor.Mode)}
	need, err := s.eng.FactsRequiredOnSend(ctx, tx, e.Type)
	if err != nil {
		return nil, err
	}
	v.DescRequired = need["description"]
	views, err := s.eng.TypeFields(ctx, tx, e.Type)
	if err != nil && !errors.Is(err, engine.ErrNotFound) {
		return nil, err
	}
	for _, st := range f.Steps {
		sv, hidden := entryStep(v, st, views, need)
		// Un passo fatto solo del canale (che il portale compila da sé) non si mostra.
		if hidden > 0 && len(sv.Fields) == 0 {
			continue
		}
		v.Steps = append(v.Steps, sv)
	}
	return v, nil
}

// portalChannel: l'opzione «Portale» del campo «Canale» (chiave canale o channel, di scelta), se c'è. Il canale da cui
// è arrivata la richiesta è un dato interno: dal portale non si chiede al richiedente, si valorizza da solo.
func portalChannel(f engine.FieldView) *engine.OptionView {
	if (f.Key != "canale" && f.Key != "channel") || f.DataType != "enum" {
		return nil
	}
	for i, o := range f.Options {
		if !o.Archived && strings.EqualFold(strings.TrimSpace(o.Name), "portale") {
			return &f.Options[i]
		}
	}
	return nil
}

// draftFacts: i fatti per le condizioni dei campi, come li costruisce il modulo (nomi delle opzioni, tipo, motivazione).
func draftFacts(views []engine.FieldView, d Draft) engine.Facts {
	f := engine.Facts{}
	f.Set("type", d.Type)
	if v, ok := d.Data["driver"].(string); ok && v != "" {
		// Come la richiesta (demand.facts): la chiave e la parola italiana che il costruttore suggerisce.
		f.Set("driver", v, demand.DriverName(v))
	}
	b, _ := d.Data["is_mandatory"].(bool)
	f.Set("mandatory", b)
	raw, _ := d.Data["fields"].(map[string]any)
	for _, fv := range views {
		val, ok := raw[fv.Key]
		if !ok || val == nil || val == "" {
			continue
		}
		list, isList := val.([]any)
		if !isList {
			list = []any{val}
		}
		for _, x := range list {
			if fv.DataType == "enum" || fv.DataType == "version" {
				name := fmt.Sprint(x)
				for _, o := range fv.Options {
					if o.ID == name {
						name = o.Name
					}
				}
				f.Set(fv.Key, name)
			} else {
				f.Set(fv.Key, x)
			}
		}
	}
	return f
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// I campi personalizzati sono scelti dall'utente nel catalogo: per questo i loro valori viaggiano in mappe.
//
// checkEntryData: i campi della bozza devono essere quelli del modulo; quelli nascosti dalla condizione si scartano
// e i visibili obbligatori vanno compilati. Restituisce i campi da salvare nell'elemento.
func (s *Service) checkEntryData(ctx context.Context, tx pgx.Tx, e *Entry, d Draft) (map[string]any, error) {
	views, err := s.eng.TypeFields(ctx, tx, e.Type)
	if err != nil && !errors.Is(err, engine.ErrNotFound) {
		return nil, err
	}
	facts := draftFacts(views, d)
	raw, _ := d.Data["fields"].(map[string]any)
	planned := map[string]FormField{}
	var order []FormField
	for _, st := range e.Form.Steps {
		for _, f := range st.Fields {
			if !f.Std {
				planned[f.Key] = f
			}
			order = append(order, f)
		}
	}
	out, err := plannedEntryValues(raw, planned, views, facts)
	if err != nil {
		return nil, err
	}
	setPortalChannel(out, order, views)
	if err := requireEntryFields(out, order, views, facts, d); err != nil {
		return nil, err
	}
	return out, nil
}

// route applica le regole della voce all'elemento appena creato: tutte quelle la cui condizione è vera.
func (s *Service) route(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, routes []Route) error {
	if len(routes) == 0 {
		return nil
	}
	facts, err := s.eng.ElementFacts(ctx, tx, el)
	if err != nil {
		return err
	}
	q := portalsql.New(tx)
	for _, r := range routes {
		c, err := engine.ParseCondition(r.When)
		if err != nil || !c.Eval(facts) {
			continue
		}
		note := []string{}
		if r.Role != "" {
			member, group := "", r.GroupID
			if r.TeamID != "" {
				lead, err := q.TeamLead(ctx, r.TeamID)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				if lead != nil {
					member = *lead
				}
			}
			if member == "" && group == "" {
				note = append(note, "nessun referente")
			} else if err := engine.SetStakeholder(ctx, tx, actor, el.ID, r.Role, member, group, false); err != nil {
				return err
			}
			note = append(note, r.Role)
		}
		for _, name := range []string{priorityTags[r.Priority], strings.TrimSpace(r.Label)} {
			if name == "" {
				continue
			}
			if err := q.InsertTag(ctx, name); err != nil {
				return err
			}
			if err := q.TagElement(ctx, portalsql.TagElementParams{ElementID: el.ID, Name: name}); err != nil {
				return err
			}
			note = append(note, name)
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "rule", "portal_routing",
			routingRule{Rule: "Instradamento del portale", Action: "assign_role", Note: strings.Join(note, ", ")}, nil); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Configurazione del catalogo

type CatalogConfig struct {
	Entries    []Entry         `json:"entries"`
	Stored     bool            `json:"stored"`
	Types      []AvailableType `json:"types"`
	Standard   []NamedField    `json:"standard_fields"`
	Roles      []NamedField    `json:"roles"`
	Teams      []NamedField    `json:"teams"`
	Groups     []NamedField    `json:"groups"`
	Priorities []string        `json:"priorities"`
	// CanEdit: l'attore configura tutto il catalogo (nuove voci, ordine); le singole voci hanno il loro can_edit.
	CanEdit bool `json:"can_edit"`
}

func (s *Service) CatalogConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*CatalogConfig, error) {
	scope, err := engine.RequireAnyConfigure(ctx, tx, actor, engine.AreaPortal)
	if err != nil {
		return nil, err
	}
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	_, stored, err := s.storedEntries(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].CanEdit = scope.Can(engine.AreaPortal, engine.KindPortalEntry, entries[i].Key)
	}
	whole := scope.Can(engine.AreaPortal, "", "")
	out := &CatalogConfig{CanEdit: whole, Entries: entries, Stored: stored, Types: []AvailableType{}, Standard: []NamedField{}, Priorities: []string{"low", "medium", "high"}}
	q := portalsql.New(tx)
	types, err := q.CatalogTypes(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		fields, err := s.typeFieldKeys(ctx, tx, t.Key)
		if err != nil {
			return nil, err
		}
		out.Types = append(out.Types, AvailableType{Key: t.Key, Name: t.Name, Fields: fields})
	}
	for _, f := range StandardFields {
		out.Standard = append(out.Standard, NamedField{Key: f.Key, Name: f.Label})
	}
	roles, err := q.CatalogRoles(ctx)
	if err != nil {
		return nil, err
	}
	out.Roles = namedFields(roles, func(r portalsql.CatalogRolesRow) NamedField { return NamedField(r) })
	teams, err := q.CatalogTeams(ctx)
	if err != nil {
		return nil, err
	}
	out.Teams = namedFields(teams, func(r portalsql.CatalogTeamsRow) NamedField { return NamedField(r) })
	groups, err := q.CatalogGroups(ctx)
	if err != nil {
		return nil, err
	}
	out.Groups = namedFields(groups, func(r portalsql.CatalogGroupsRow) NamedField { return NamedField(r) })
	return out, nil
}

// namedFields converte le righe di un elenco chiave-nome; un elenco vuoto resta [] e non null.
func namedFields[T any](rows []T, conv func(T) NamedField) []NamedField {
	out := make([]NamedField, len(rows))
	for i, r := range rows {
		out[i] = conv(r)
	}
	return out
}

// ensureStored salva il catalogo di sempre alla prima modifica, così le voci non spariscono.
func (s *Service) ensureStored(ctx context.Context, tx pgx.Tx, actor engine.Actor) error {
	_, stored, err := s.storedEntries(ctx, tx)
	if err != nil || stored {
		return err
	}
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return err
	}
	q := portalsql.New(tx)
	for i, e := range entries {
		form, _ := json.Marshal(e.Form)
		// Il conflitto si ignora: con due prime modifiche insieme la seconda trova le voci già scritte.
		if err := q.EnsureEntry(ctx, portalsql.EnsureEntryParams{ID: db.NewID(), Key: e.Key, Label: e.Label, Description: e.Description, Icon: e.Icon,
			TypeKey: e.Type, Position: i, Form: form, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return nil
}

type EntryInput struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Icon        string `json:"icon"`
	Type        string `json:"type"`
}

func slug(s string) string {
	repl := strings.NewReplacer("à", "a", "è", "e", "é", "e", "ì", "i", "ò", "o", "ù", "u")
	var b strings.Builder
	dash := true
	for _, r := range repl.Replace(strings.ToLower(s)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" || !unicode.IsLetter(rune(out[0])) {
		out = "voce-" + out
	}
	out = strings.Trim(out, "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	return out
}

func cleanMeta(label, description, category, icon string) (string, string, string, string, error) {
	label, description, category, icon = strings.TrimSpace(label), strings.TrimSpace(description), strings.TrimSpace(category), strings.TrimSpace(icon)
	if label == "" || len(label) > 80 || len(description) > 400 || len(category) > 60 || len(icon) > 30 {
		return "", "", "", "", engine.InvalidCode("validation.portal.entry_text_limits", "label", "voce: nome da 1 a 80 caratteri, descrizione fino a 400, categoria fino a 60")
	}
	if icon == "" {
		icon = "doc"
	}
	return label, description, category, icon, nil
}

// CreateEntry aggiunge una voce al catalogo, con il modulo di sempre per il suo tipo.
func (s *Service) CreateEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, in EntryInput) (*Entry, error) {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return nil, err
	}
	label, desc, cat, icon, err := cleanMeta(in.Label, in.Description, in.Category, in.Icon)
	if err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	if _, err := q.ActiveTypeName(ctx, in.Type); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("type", "", "tipo «%s» inesistente", in.Type)
	} else if err != nil {
		return nil, err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return nil, err
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		key = slug(label)
	}
	base := key
	for n := 2; ; n++ {
		taken, err := q.EntryKeyTaken(ctx, key)
		if err != nil {
			return nil, err
		}
		if !taken {
			break
		}
		if in.Key != "" {
			return nil, engine.InvalidParams("validation.portal.entry_key_taken", "key", map[string]any{"key": key}, "la voce «%s» esiste già", key)
		}
		key = fmt.Sprintf("%s-%d", base, n)
	}
	fields, err := s.typeFieldKeys(ctx, tx, in.Type)
	if err != nil {
		return nil, err
	}
	pt := PortalType{Type: in.Type, Fields: []string{}, Standard: []string{}}
	for _, f := range fields {
		pt.Fields = append(pt.Fields, f.Key)
	}
	if in.Type == requestType {
		for _, f := range StandardFields {
			pt.Standard = append(pt.Standard, f.Key)
		}
	}
	form, _ := json.Marshal(defaultForm(pt))
	if err := q.CreateEntry(ctx, portalsql.CreateEntryParams{ID: db.NewID(), Key: key, Label: label, Description: desc, Category: cat, Icon: icon,
		TypeKey: in.Type, Form: form, MemberID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := q.EnablePortalForType(ctx, in.Type); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.create", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

func (s *Service) auditEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, key string) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "portal_entry", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: key})
}

func (s *Service) oneEntry(ctx context.Context, tx pgx.Tx, key string) (*Entry, error) {
	_, entries, err := s.loadPortal(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].Key == key {
			return &entries[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// EntryPatch: nome, descrizione, categoria, icona, attivazione e gruppo valgono subito; il modulo va in bozza.
type EntryPatch struct {
	Label       *string    `json:"label"`
	Description *string    `json:"description"`
	Category    *string    `json:"category"`
	Icon        *string    `json:"icon"`
	Active      *bool      `json:"active"`
	GroupID     *string    `json:"group_id"`
	Form        *EntryForm `json:"form"`
}

func (s *Service) UpdateEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in EntryPatch) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return nil, err
	}
	cur, err := s.oneEntry(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	str := func(p *string, def string) string {
		if p != nil {
			return *p
		}
		return def
	}
	label, desc, cat, icon, err := cleanMeta(str(in.Label, cur.Label), str(in.Description, cur.Description), str(in.Category, cur.Category), str(in.Icon, cur.Icon))
	if err != nil {
		return nil, err
	}
	active := cur.Active
	if in.Active != nil {
		active = *in.Active
	}
	group := cur.GroupID
	if in.GroupID != nil {
		group = strings.TrimSpace(*in.GroupID)
		if group != "" {
			if !uuidOK(group) {
				return nil, engine.InvalidCode("validation.portal.group_unknown", "group_id", "il gruppo scelto non esiste")
			}
			ok, err := portalsql.New(tx).GroupExists(ctx, group)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, engine.InvalidCode("validation.portal.group_unknown", "group_id", "il gruppo scelto non esiste")
			}
		}
	}
	var draft []byte
	if in.Form != nil {
		f, err := s.cleanForm(ctx, tx, cur.Type, *in.Form)
		if err != nil {
			return nil, err
		}
		draft, _ = json.Marshal(f)
	}
	if err := portalsql.New(tx).UpdateEntry(ctx, portalsql.UpdateEntryParams{Key: key, Label: label, Description: desc, Category: cat, Icon: icon, Active: active,
		GroupID: group, Draft: draft, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.update", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// PublishEntry rende pubblico il modulo in bozza.
func (s *Service) PublishEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	n, err := q.PublishEntry(ctx, portalsql.PublishEntryParams{Key: key, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		if _, err := s.oneEntry(ctx, tx, key); err != nil {
			return nil, err
		}
		return nil, engine.InvalidCode("validation.portal.nothing_to_publish", "form", "non ci sono modifiche da pubblicare")
	}
	if err := q.EnablePortalForEntryType(ctx, key); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.publish", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// DiscardEntryDraft scarta le modifiche non pubblicate.
func (s *Service) DiscardEntryDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Entry, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	if err := portalsql.New(tx).DiscardEntryDraft(ctx, key); err != nil {
		return nil, err
	}
	if err := s.auditEntry(ctx, tx, actor, "portal.entry.discard", key); err != nil {
		return nil, err
	}
	return s.oneEntry(ctx, tx, key)
}

// ReorderEntries: l'ordine delle carte nel catalogo.
func (s *Service) ReorderEntries(ctx context.Context, tx pgx.Tx, actor engine.Actor, keys []string) error {
	if err := requirePortal(ctx, tx, actor); err != nil {
		return err
	}
	if err := s.ensureStored(ctx, tx, actor); err != nil {
		return err
	}
	if err := portalsql.New(tx).ReorderEntries(ctx, keys); err != nil {
		return err
	}
	return s.auditEntry(ctx, tx, actor, "portal.entry.reorder", "")
}

// EntryPreview: la voce come la vedrebbe il richiedente con il modulo in modifica, e le unità per il campo «unità».
type EntryPreview struct {
	Entry  EntryView    `json:"entry"`
	Units  []NamedField `json:"units"`
	MyUnit string       `json:"my_unit"`
}

func (s *Service) PreviewEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, form EntryForm) (*EntryPreview, error) {
	if err := requirePortalEntry(ctx, tx, actor, key); err != nil {
		return nil, err
	}
	cur, err := s.oneEntry(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	f, err := s.cleanForm(ctx, tx, cur.Type, form)
	if err != nil {
		return nil, err
	}
	v, err := s.entryView(ctx, tx, *cur, f)
	if err != nil {
		return nil, err
	}
	units, mine, err := s.unitsFor(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	return &EntryPreview{Entry: *v, Units: units, MyUnit: mine}, nil
}

func formLimit(code string, params map[string]any, msg string, args ...any) error {
	return engine.InvalidParams(code, "form", params, msg, args...)
}

// cleanForm controlla il modulo contro il tipo: campi esistenti e non ripetuti, condizioni valide, regole coerenti.
func (s *Service) cleanForm(ctx context.Context, tx pgx.Tx, typeKey string, in EntryForm) (EntryForm, error) {
	normalizeForm(&in)
	var err error
	if in.Intro, err = formTrim(in.Intro, 1000, "intro"); err != nil {
		return in, err
	}
	if in.TitleLabel, err = formTrim(in.TitleLabel, 120, "title_label"); err != nil {
		return in, err
	}
	if in.DescLabel, err = formTrim(in.DescLabel, 120, "desc_label"); err != nil {
		return in, err
	}
	if len(in.Steps) > maxSteps {
		return in, formLimit("validation.portal.form_too_many_steps", map[string]any{"max": maxSteps}, "al massimo %d passi", maxSteps)
	}
	fields, err := s.typeFieldKeys(ctx, tx, typeKey)
	if err != nil {
		return in, err
	}
	q := portalsql.New(tx)
	known := map[string]bool{}
	for _, f := range fields {
		known[f.Key] = true
	}
	if err := cleanFormSteps(&in, typeKey, known); err != nil {
		return in, err
	}
	if err := s.cleanSponsor(ctx, tx, &in); err != nil {
		return in, err
	}
	if len(in.Routes) > maxRoutes {
		return in, formLimit("validation.portal.route_too_many", map[string]any{"max": maxRoutes}, "al massimo %d regole", maxRoutes)
	}
	if err := cleanFormRoutes(ctx, q, &in); err != nil {
		return in, err
	}
	return in, nil
}

// cleanSponsor controlla la regola dello sponsor del modulo: la persona fissa deve esistere ed essere attiva.
func (s *Service) cleanSponsor(ctx context.Context, tx pgx.Tx, in *EntryForm) error {
	switch in.Sponsor.Mode {
	case "", "requester", "unit_manager":
		in.Sponsor.MemberID = ""
	case "member":
		ok, err := activeMember(ctx, tx, in.Sponsor.MemberID)
		if err != nil {
			return err
		}
		if !ok {
			return formLimit("validation.portal.sponsor_member", nil, "scegli la persona che fa da sponsor")
		}
	default:
		return formLimit("validation.portal.sponsor_mode", nil, "scelta dello sponsor non valida")
	}
	return nil
}

// ---------------------------------------------------------------------------
// «È questa»: invece di un duplicato, la persona si aggiunge alla richiesta già aperta.

// Support aggiunge la persona come richiedente della richiesta simile e un commento; restituisce la chiave.
func (s *Service) Support(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, text string) (string, error) {
	if !canPortal(actor) {
		return "", engine.ErrForbidden
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2000 {
		return "", engine.InvalidCode("validation.portal.support_text", "comment", "scrivi una riga per dire che hai la stessa esigenza")
	}
	q := portalsql.New(tx)
	target, err := q.SupportTarget(ctx, portalsql.SupportTargetParams{MemberID: actor.MemberID, Ref: ref, CanRead: actor.Has(rbac.ElementRead)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	id, key := target.ID, sqlval.Deref(target.Ref)
	if !target.Mine {
		role, err := q.RequesterRoleExists(ctx)
		if err != nil {
			return "", err
		}
		if role {
			if err := engine.SetStakeholder(ctx, tx, actor, id, "requester", actor.MemberID, "", false); err != nil {
				return "", err
			}
		}
	}
	cid := db.NewID()
	body, _ := json.Marshal(commentBody{Format: "markdown", Mentions: []any{}})
	if err := q.AddComment(ctx, portalsql.AddCommentParams{ID: cid, ElementID: id, AuthorID: &actor.MemberID, Body: body, BodyText: text}); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "comment", "added", commentAdded{CommentID: cid}, nil); err != nil {
		return "", err
	}
	return key, audit.Append(ctx, tx, audit.Event{Action: "portal.support", EntityType: "element", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// ---------------------------------------------------------------------------
// Sponsor delle richieste del portale

// sponsorText dice al richiedente chi indicherà lo sponsor quando il modulo non glielo chiede.
func sponsorText(mode string) string {
	switch mode {
	case "unit_manager":
		return "Lo sponsor sarà il responsabile dell'unità richiedente."
	case "member":
		return "Lo sponsor è già stabilito per questo tipo di richiesta."
	case "requester":
		return ""
	}
	return "Lo sponsor lo indicherà il demand manager durante la valutazione."
}

// activeMember: il membro esiste, è attivo e non è solo del portale (può fare lo sponsor).
func activeMember(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	if !uuidOK(id) {
		return false, nil
	}
	return portalsql.New(tx).ActiveStandardMember(ctx, id)
}

// applySponsor applica la regola dello sponsor della voce. La scelta del richiedente sostituisce quella di
// prima (anche quando modifica la richiesta tornata in bozza); le altre regole valgono solo se manca lo sponsor.
func (s *Service) applySponsor(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, rule SponsorRule, data map[string]any) error {
	q := portalsql.New(tx)
	has, err := q.SponsorPresent(ctx, el.ID)
	if err != nil {
		return err
	}
	member, replace := "", false
	switch rule.Mode {
	case "requester":
		id, _ := data["sponsor_id"].(string)
		if id = strings.TrimSpace(id); id == "" {
			return nil
		}
		ok, err := activeMember(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.portal.sponsor_member", "sponsor_id", "scegli la persona che fa da sponsor")
		}
		member, replace = id, true
	case "unit_manager":
		if has {
			return nil
		}
		unit, _ := data["requesting_unit_id"].(string)
		if !uuidOK(unit) {
			u, err := q.RequestingUnit(ctx, el.ID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			unit = sqlval.Deref(u)
		}
		if !uuidOK(unit) {
			return nil
		}
		mgr, err := q.UnitManager(ctx, unit)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if mgr == nil {
			return nil
		}
		member = *mgr
	case "member":
		if has {
			return nil
		}
		ok, err := activeMember(ctx, tx, rule.MemberID)
		if err != nil || !ok {
			return err
		}
		member = rule.MemberID
	default:
		return nil
	}
	if err := engine.SetStakeholder(ctx, tx, actor, el.ID, "sponsor", member, "", replace); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "rule", "portal_sponsor",
		routingRule{Rule: "Sponsor dal portale", Action: "assign_role", Note: rule.Mode}, nil)
}

// PortalPeople cerca per nome le persone che possono fare da sponsor (al massimo 20), per il modulo del portale.
func (s *Service) PortalPeople(ctx context.Context, tx pgx.Tx, actor engine.Actor, text string) ([]NamedField, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	text = strings.TrimSpace(text)
	out := []NamedField{}
	if len([]rune(text)) < 2 {
		return out, nil
	}
	if len(text) > 100 {
		text = text[:100]
	}
	like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
	rows, err := portalsql.New(tx).PortalPeople(ctx, like)
	if err != nil {
		return nil, err
	}
	return namedFields(rows, func(r portalsql.PortalPeopleRow) NamedField { return NamedField(r) }), nil
}

// entryDescLabel è il nome con cui il modulo chiama la descrizione del bisogno.
func entryDescLabel(e *Entry) string {
	if e.Form.DescLabel != "" {
		return e.Form.DescLabel
	}
	return "Descrizione"
}

// formTrim pulisce un testo del modulo e rifiuta quello oltre il limite di caratteri.
func formTrim(v string, max int, what string) (string, error) {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > max {
		return "", formLimit("validation.portal.form_text_limits", map[string]any{"what": what, "max": max}, "«%s»: massimo %d caratteri", what, max)
	}
	return v, nil
}

// cleanFormSteps controlla i passi del modulo: campi del tipo, mai ripetuti, testi nei limiti, condizioni valide.
func cleanFormSteps(in *EntryForm, typeKey string, known map[string]bool) error {
	var err error
	seen := map[string]bool{}
	for i := range in.Steps {
		st := &in.Steps[i]
		if st.Preset != "" && st.Preset != "context" && st.Preset != "details" {
			st.Preset = ""
		}
		if st.Title, err = formTrim(st.Title, 80, "title"); err != nil {
			return err
		}
		if st.Intro, err = formTrim(st.Intro, 1000, "intro"); err != nil {
			return err
		}
		for j := range st.Fields {
			f := &st.Fields[j]
			id := f.Key
			if f.Std {
				id = "std:" + f.Key
				if typeKey != requestType || !standardKnown(f.Key) {
					return formLimit("validation.portal.form_field_unknown", map[string]any{"field": f.Key}, "il dato «%s» non è disponibile per questo tipo", f.Key)
				}
			} else if !known[f.Key] {
				return formLimit("validation.portal.form_field_unknown", map[string]any{"field": f.Key}, "il campo «%s» non è del tipo", f.Key)
			}
			if seen[id] {
				return formLimit("validation.portal.form_field_repeated", map[string]any{"field": f.Key}, "il campo «%s» è ripetuto", f.Key)
			}
			seen[id] = true
			if f.Label, err = formTrim(f.Label, 120, "label"); err != nil {
				return err
			}
			if f.Help, err = formTrim(f.Help, 300, "help"); err != nil {
				return err
			}
			if f.VisibleWhen = strings.TrimSpace(f.VisibleWhen); f.VisibleWhen != "" {
				if _, err := engine.ParseCondition(f.VisibleWhen); err != nil {
					return formLimit("validation.portal.condition_invalid", map[string]any{"field": f.Key}, "condizione del campo «%s» non valida: %v", f.Key, err)
				}
			}
		}
	}
	return nil
}

// cleanFormRoutes normalizza e controlla le regole di instradamento: condizione, priorità, ruolo e destinatario esistenti.
func cleanFormRoutes(ctx context.Context, q *portalsql.Queries, in *EntryForm) error {
	var err error
	for i := range in.Routes {
		r := &in.Routes[i]
		r.When, r.Role, r.TeamID, r.GroupID, r.Label = strings.TrimSpace(r.When), strings.TrimSpace(r.Role), strings.TrimSpace(r.TeamID), strings.TrimSpace(r.GroupID), strings.TrimSpace(r.Label)
		if _, err := engine.ParseCondition(r.When); err != nil {
			return formLimit("validation.portal.condition_invalid", map[string]any{"field": fmt.Sprint(i + 1)}, "condizione della regola %d non valida: %v", i+1, err)
		}
		if r.Priority != "" && priorityTags[r.Priority] == "" {
			return formLimit("validation.portal.route_priority_invalid", map[string]any{"rule": i + 1}, "regola %d: priorità non valida", i+1)
		}
		if len([]rune(r.Label)) > 40 {
			return formLimit("validation.portal.form_text_limits", map[string]any{"what": "label", "max": 40}, "l'etichetta iniziale ha al massimo 40 caratteri")
		}
		if (r.Role == "") != (r.TeamID == "" && r.GroupID == "") || (r.TeamID != "" && r.GroupID != "") {
			return formLimit("validation.portal.route_target_required", map[string]any{"rule": i + 1}, "regola %d: indica il ruolo e un team oppure un gruppo", i+1)
		}
		if r.Role != "" {
			ok, err := q.ObjectRoleExists(ctx, r.Role)
			if err != nil {
				return err
			}
			if !ok {
				return formLimit("validation.portal.route_role_unknown", map[string]any{"rule": i + 1}, "regola %d: il ruolo non esiste", i+1)
			}
		}
		for _, t := range []struct {
			id     string
			exists func(context.Context, string) (bool, error)
		}{{r.TeamID, q.TeamExists}, {r.GroupID, q.GroupExists}} {
			if t.id == "" {
				continue
			}
			ok := false
			if uuidOK(t.id) {
				if ok, err = t.exists(ctx, t.id); err != nil {
					return err
				}
			}
			if !ok {
				return formLimit("validation.portal.route_target_unknown", map[string]any{"rule": i + 1}, "regola %d: il team o il gruppo non esiste", i+1)
			}
		}
	}
	return nil
}

// entryStep costruisce un passo del modulo; i campi personalizzati finiscono anche nell'elenco dei campi della vista.
// Restituisce quanti campi erano il canale nascosto.
func entryStep(v *EntryView, st FormStep, views []engine.FieldView, need map[string]bool) (StepView, int) {
	sv := StepView{Preset: st.Preset, Title: st.Title, Intro: st.Intro, Fields: []StepField{}}
	hidden := 0
	for _, ff := range st.Fields {
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == ff.Key && !x.Archived }); i >= 0 && !ff.Std && portalChannel(views[i]) != nil {
			hidden++
			continue
		}
		sf := StepField(ff)
		if ff.Std && ff.Key == "requesting_unit_id" && need["unit"] {
			sf.Required = true // il processo in vigore chiede l'unità richiedente per inviare
		}
		if !ff.Std {
			fv, ok := customFieldView(views, ff, &sf)
			if !ok {
				continue
			}
			v.Fields = append(v.Fields, fv)
		}
		sv.Fields = append(sv.Fields, sf)
	}
	return sv, hidden
}

// customFieldView applica a un campo del processo le etichette e gli obblighi che la voce di catalogo gli dà.
func customFieldView(views []engine.FieldView, ff FormField, sf *StepField) (engine.FieldView, bool) {
	i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == ff.Key && !x.Archived })
	if i < 0 {
		return engine.FieldView{}, false
	}
	fv := views[i]
	if ff.Label != "" {
		fv.Name = ff.Label
	}
	if ff.Help != "" {
		fv.Help = ff.Help
	}
	if ff.Required {
		fv.Required, fv.RequiredNow = true, true
	}
	if ff.VisibleWhen != "" {
		fv.VisibleWhen = ff.VisibleWhen
	}
	sf.Label = fv.Name
	sf.Required = fv.Required
	sf.VisibleWhen = fv.VisibleWhen
	return fv, true
}

// fieldVisible dice se la condizione del campo (o, in mancanza, quella di base del processo) vale per i fatti della bozza.
func fieldVisible(facts engine.Facts, f FormField, base string) bool {
	cond := f.VisibleWhen
	if cond == "" {
		cond = base
	}
	if cond == "" {
		return true
	}
	c, err := engine.ParseCondition(cond)
	return err != nil || c.Eval(facts)
}

// plannedEntryValues tiene i valori dei campi previsti dal modulo e visibili, scartando i vuoti e i nascosti.
func plannedEntryValues(raw map[string]any, planned map[string]FormField, views []engine.FieldView, facts engine.Facts) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range raw {
		f, ok := planned[k]
		if !ok {
			return nil, engine.InvalidParams("validation.report.portal_field_not_planned", "fields", map[string]any{"field": k}, "il campo «%s» non è previsto nel portale", k)
		}
		base := ""
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == k }); i >= 0 {
			base = views[i].VisibleWhen
		}
		if !fieldVisible(facts, f, base) {
			continue
		}
		if !emptyValue(v) {
			out[k] = v
		}
	}
	return out, nil
}

// setPortalChannel imposta il canale d'origine: non lo sceglie il richiedente, è «Portale» se l'opzione esiste.
func setPortalChannel(out map[string]any, order []FormField, views []engine.FieldView) {
	for _, f := range order {
		if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == f.Key && !x.Archived }); i >= 0 && !f.Std {
			if o := portalChannel(views[i]); o != nil {
				if views[i].Multi {
					out[f.Key] = []any{o.ID}
				} else {
					out[f.Key] = o.ID
				}
			}
		}
	}
}

// requireEntryFields rifiuta la bozza se un campo obbligatorio e visibile è vuoto.
func requireEntryFields(out map[string]any, order []FormField, views []engine.FieldView, facts engine.Facts, d Draft) error {
	for _, f := range order {
		if !f.Required || !fieldVisible(facts, f, "") {
			continue
		}
		var v any
		if f.Std {
			v = d.Data[f.Key]
			if b, ok := v.(bool); ok && !b {
				v = nil
			}
		} else {
			v = out[f.Key]
		}
		if emptyValue(v) {
			label := f.Label
			if label == "" {
				label = f.Key
				if i := slices.IndexFunc(views, func(x engine.FieldView) bool { return x.Key == f.Key }); i >= 0 {
					label = views[i].Name
				}
			}
			return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": label}, "il campo «%s» è obbligatorio", label)
		}
	}
	return nil
}
