package report

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

import (
	"regexp"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/db"
	"slices"
	"unicode"
)

// Portale del richiedente Il richiedente ha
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

// draftReadOnly: il testo della bozza per chi la legge senza averla aperta.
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
	q := portalsql.New(tx)
	row, err := q.PortalSettings(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		ps.Welcome, ps.UpdatedAt = row.Welcome, &row.UpdatedAt
		if err := json.Unmarshal(row.Types, &ps.Types); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.PhaseTexts, &ps.PhaseTexts); err != nil {
			return nil, err
		}
	}
	if ps.UpdatedAt == nil || len(ps.Types) == 0 {
		exposed, err := q.ExposedTypes(ctx)
		if err != nil {
			return nil, err
		}
		if ps.UpdatedAt == nil {
			for _, kn := range exposed {
				fields, err := s.typeFieldKeys(ctx, tx, kn.Key)
				if err != nil {
					return nil, err
				}
				pt := PortalType{Type: kn.Key, Label: kn.Name, Fields: []string{}, Standard: []string{}}
				for _, f := range fields {
					pt.Fields = append(pt.Fields, f.Key)
				}
				if kn.Key == requestType {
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
	types, err := portalsql.New(tx).AvailableTypes(ctx)
	if err != nil {
		return nil, err
	}
	ps.Available = []AvailableType{}
	for _, kn := range types {
		fields, err := s.typeFieldKeys(ctx, tx, kn.Key)
		if err != nil {
			return nil, err
		}
		ps.Available = append(ps.Available, AvailableType{Key: kn.Key, Name: kn.Name, Fields: fields})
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
	raw, err := portalsql.New(tx).ProcessDefinition(ctx, versionID)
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
		clean, err := cleanPhaseTexts(*in.PhaseTexts)
		if err != nil {
			return nil, err
		}
		cur.PhaseTexts = clean
	}
	if in.Types != nil {
		out, err := s.cleanPortalTypes(ctx, tx, *in.Types)
		if err != nil {
			return nil, err
		}
		cur.Types = out
		if err := s.syncPortalTypes(ctx, tx, out); err != nil {
			return nil, err
		}
	}
	types, _ := json.Marshal(cur.Types)
	texts, _ := json.Marshal(cur.PhaseTexts)
	if err := portalsql.New(tx).SaveSettings(ctx, portalsql.SaveSettingsParams{Welcome: cur.Welcome, Types: types, PhaseTexts: texts,
		UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "portal.settings.update", EntityType: "portal_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, portalSettingsAudit{Types: len(cur.Types)}); err != nil {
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
	ID    string `json:"id"`
	Entry string `json:"entry"` // voce di catalogo (senza catalogo, la chiave del tipo)
	Type  string `json:"type"`
	Title string `json:"title"`
	// Data: i dati del modulo. Resta una mappa perché contiene i campi personalizzati scelti dalla voce di catalogo.
	Data map[string]any `json:"data"`
	Step int            `json:"step"`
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
	// Asked: chi la segue ha fatto una domanda a cui il richiedente non ha ancora risposto.
	Asked bool `json:"asked,omitempty"`
	// Role: il ruolo di chi guarda quando non è il richiedente (sponsor, referente di business).
	Role string `json:"role,omitempty"`
}

type Portal struct {
	Welcome string           `json:"welcome"`
	Types   []PortalTypeView `json:"types"`
	// Entries: le voci del catalogo che la persona può usare, ciascuna con il suo modulo.
	Entries []EntryView  `json:"entries"`
	Units   []NamedField `json:"units"`
	// MyUnit è l'unità di cui la persona fa parte (unit_members): il portale la propone già scelta.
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
			in, err := s.inGroup(ctx, tx, actor, e.GroupID)
			if err != nil {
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

func (s *Service) myRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, ps *PortalSettings) ([]MyRequest, error) {
	rows, err := portalsql.New(tx).MyRequests(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]MyRequest, len(rows))
	typeKeys := map[string]string{}
	for i, r := range rows {
		out[i] = myRequestOf(r)
		typeKeys[r.ID] = r.TypeKey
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
			out[i].Text = draftReadOnly // chi la legge soltanto non la modifica né la invia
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
	// Project: il progetto nato dalla richiesta e il suo avanzamento (portal_project.go); assente se non c'è.
	Project *PortalProject `json:"project,omitempty"`
	// ContinuesIn: un'altra richiesta del richiedente la riprende («riproposta come DEM-19»).
	ContinuesIn *KeyTitle `json:"continues_in,omitempty"`
	NextStep    string    `json:"next_step"`
	// NextAsk: che cosa serve da chi guarda nel passo che viene.
	NextAsk    string   `json:"next_ask"`
	FollowedBy []Person `json:"followed_by"`
	// Asks: i documenti del progetto collegato che la persona scrive o approva.
	Asks []DocAsk `json:"asks"`
	// Clarifications: domande di chi la segue (aperte in cima) e le risposte; anche le domande dei rimandi in bozza.
	Clarifications []Clarification `json:"clarifications"`
	// CanAnswer: chi guarda è il richiedente e può rispondere alle domande aperte.
	CanAnswer bool `json:"can_answer"`
	// MyRole: il ruolo di chi guarda quando non è il richiedente (sponsor, referente): la pagina è di sola lettura.
	MyRole  string       `json:"my_role,omitempty"`
	Data    []LabelValue `json:"data"`
	Actions []Action     `json:"actions"` // passaggi che il richiedente può fare (invia, ritira)
	// Withdraw: «Non mi serve più» (ritiro subito o richiesta di chiusura).
	Withdraw *WithdrawInfo `json:"withdraw,omitempty"`
	// Returned: l'ultimo passaggio di fase con il commento di chi l'ha fatto (rimandata in bozza,
	// respinta, sospesa…): il richiedente sa che cosa correggere o perché.
	Returned *ReturnNote `json:"returned,omitempty"`
	// Edit: la richiesta è in bozza e il richiedente la modifica con il modulo del portale già compilato.
	Edit *PortalEdit `json:"edit,omitempty"`
	// Nudge: «Sollecita» chi la segue; assente se non c'è nessuno a cui scrivere.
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
	Entry string `json:"entry"`
	Title string `json:"title"`
	// Data: come la bozza del modulo (mappa perché contiene campi personalizzati).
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
	// At: per un passo fatto quando è stato completato, per quello corrente da quando c'è.
	At *time.Time `json:"at,omitempty"`
}

// Contact è una persona da cui farsi rispondere, con l'indirizzo se c'è.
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

// DocAsk è un documento del progetto collegato che la persona scrive o approva («Cosa ti chiederemo»).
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
	// Missing: i campi obbligatori che mancano per il passaggio: il portale li scrive sotto il pulsante spento.
	Missing []string `json:"missing,omitempty"`
}

// PortalRequest legge la richiesta come la vede chi l'ha aperta, un passo alla volta nello stesso ordine di letture.
func (s *Service) PortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*PortalRequest, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	onlyDecides, myRole, err := s.portalAccess(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	v := &portalView{s: s, tx: tx, actor: actor, el: el, q: portalsql.New(tx), onlyDecides: onlyDecides}
	if err := v.begin(ctx, myRole); err != nil {
		return nil, err
	}
	entered, err := phaseEntries(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if len(v.main) > 0 {
		if _, ok := entered[v.main[0]]; !ok {
			entered[v.main[0]] = el.CreatedAt
		}
	}
	stoppedAt, err := v.conclusion(ctx, actor, entered)
	if err != nil {
		return nil, err
	}
	// Il progetto nato dalla richiesta: chi la segue dal portale ne vede l'avanzamento senza aprirlo.
	if el.TypeKey == requestType {
		if v.out.Project, err = s.portalProject(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	}
	v.buildPath(entered, stoppedAt)
	v.buildNextStep()
	if err := v.followers(ctx); err != nil {
		return nil, err
	}
	if err := v.requesterData(ctx); err != nil {
		return nil, err
	}
	if err := v.actions(ctx); err != nil {
		return nil, err
	}
	if err := v.tail(ctx); err != nil {
		return nil, err
	}
	if onlyDecides {
		return v.out, nil
	}
	if v.out.Edit, err = s.portalEdit(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return v.out, nil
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
	r, err := portalsql.New(tx).LastOutcome(ctx, portalsql.LastOutcomeParams{ElementID: el.ID, State: el.State})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.ToState != el.State {
		return nil, nil
	}
	return &Outcome{From: r.FromState, At: r.CreatedAt, By: r.By, Comment: strings.TrimSpace(r.Comment)}, nil
}

// deliveredOf: che cosa ha prodotto una richiesta conclusa: il progetto che la realizza, l'ultimo rilascio in produzione
// dei change che la citano e la sua data.
func deliveredOf(ctx context.Context, tx pgx.Tx, requestID string) (*Delivered, error) {
	var d Delivered
	q := portalsql.New(tx)
	pj, err := q.DeliveredProject(ctx, requestID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	case pj.Key != "":
		d.Project = &KeyTitle{Key: pj.Key, Title: pj.Title}
	}
	rel, err := q.DeliveredRelease(ctx, requestID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		d.Release, d.ReleasedAt = rel.Version, &rel.ReleasedAt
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
	q := portalsql.New(tx)
	texts, err := q.ContinuationComments(ctx, el.ID)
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
		t, err := q.ContinuationTarget(ctx, portalsql.ContinuationTargetParams{Ref: k, MemberID: actor.MemberID})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &KeyTitle{Key: sqlval.Deref(t.Ref), Title: t.Title}, nil
	}
	return nil, nil
}

// phaseEntries: quando la richiesta è entrata per l'ultima volta in ogni fase, dalla storia dei passaggi.
func phaseEntries(ctx context.Context, tx pgx.Tx, elementID string) (map[string]time.Time, error) {
	rows, err := portalsql.New(tx).PhaseEntries(ctx, elementID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(rows))
	for _, r := range rows {
		out[sqlval.Deref(r.Name)] = r.EnteredAt
	}
	return out, nil
}

// groupContacts: alcune persone attive del gruppo, con l'indirizzo, da cui farsi rispondere. Chi amministra
// l'organizzazione non è una persona a cui rivolgersi per una richiesta: compare solo se nel gruppo non c'è nessun altro.
func groupContacts(ctx context.Context, tx pgx.Tx, groupID string, limit int) ([]Contact, error) {
	q := portalsql.New(tx)
	rows, err := q.GroupContacts(ctx, portalsql.GroupContactsParams{GroupID: groupID, MaxRows: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Contact, len(rows))
	for i, r := range rows {
		out[i] = Contact(r)
	}
	if len(out) == 0 {
		// Solo amministratori nel gruppo: meglio loro di nessuno.
		fallback, err := q.GroupContactsAny(ctx, portalsql.GroupContactsAnyParams{GroupID: groupID, MaxRows: int32(limit)})
		if err != nil {
			return nil, err
		}
		for _, r := range fallback {
			out = append(out, Contact(r))
		}
	}
	return out, nil
}

// requestDocs: i documenti del progetto collegato alla richiesta (project_requests) che la persona scrive (autrice
// indicata dal piano documentale) o approva (revisore della pagina): «Cosa ti chiederemo». Solo l'elenco: la
// scrittura è nell'editor dei documenti del portale (modulo pianodoc).
func requestDocs(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]DocAsk, error) {
	out := []DocAsk{}
	if !engine.IsUUID(actor.MemberID) {
		return out, nil
	}
	rows, err := portalsql.New(tx).RequestDocs(ctx, portalsql.RequestDocsParams{MemberID: actor.MemberID, RequestID: requestID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d := DocAsk(r)
		if !d.Author {
			d.PageKey = "" // la pagina si apre dal portale solo a chi la scrive
		}
		out = append(out, d)
	}
	return out, nil
}

// defaultAskTexts: che cosa serve dal richiedente nel passo che viene, quando nessun documento lo dice.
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
// o da approvare): solo allora si rimanda a lei.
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
	// Una bozza: serve che chi l'ha aperta la completi e la invii; chi la legge soltanto non ha niente da fare.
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
	r, err := portalsql.New(tx).LastStateChange(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n := ReturnNote{Comment: strings.TrimSpace(r.Comment), From: r.FromState, To: r.ToState, By: r.By, At: r.CreatedAt}
	if n.Comment == "" || n.To != el.State || (r.ActorID != "" && r.ActorID == actor.MemberID) {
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
// lo stesso modulo («Correggi»): chi la segue riceve l'avviso. Dalla presa in carico in poi si segnala una correzione.
// sent dice che la richiesta è già stata inviata.
func (s *Service) canEditFromPortal(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (ok, sent bool, err error) {
	if el.StateCategory != "todo" {
		return false, false, nil
	}
	if !engine.WritesOn(actor, el.UnitID, el.SharedWrite) && (el.ReporterID == nil || *el.ReporterID != actor.MemberID) {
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
	q := portalsql.New(tx)
	if el.TypeKey == requestType {
		dd, err := q.DemandEditData(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		unit, driver, mandatory, deadline, desired := dd.RequestingUnitID, dd.Driver, dd.IsMandatory, dd.RegulatoryDeadline, dd.DesiredDate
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
		sp, err := q.RequestSponsor(ctx, el.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if sp.ID != "" {
			data["sponsor_id"], out.SponsorName = sp.ID, sp.DisplayName
		}
	}
	return out, nil
}

// PortalEditInput è la richiesta modificata dal modulo del portale.
type PortalEditInput struct {
	Title string `json:"title"`
	// Data: i dati del modulo, con i campi personalizzati della voce (chiavi non note al codice).
	Data    map[string]any `json:"data"`
	Version int            `json:"version"`
}

// UpdatePortalRequest salva le modifiche del richiedente alla sua richiesta in bozza:
// Gli stessi controlli dell'invio dal portale (campi del modulo, obbligatori visibili), poi titolo,
// descrizione, campi, dati della domanda e sponsor. Inviarla resta un passaggio a parte.
func (s *Service) UpdatePortalRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in PortalEditInput) (*engine.Element, error) {
	if !canPortal(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	entry, wasSent, err := s.editableEntry(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if err := s.writePortalEdit(ctx, tx, actor, el, entry, in); err != nil {
		return nil, err
	}
	// Corretta dopo l'invio: chi la segue lo sa subito, senza dover rileggere tutta la richiesta.
	if wasSent {
		_, members, groups, err := deciders(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReferent, ElementID: el.ID, ActorID: actor.MemberID, Members: members, Groups: groups},
			eventNotice{Event: "request_corrected"}); err != nil {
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
	day := func(k string) (*time.Time, error) {
		v := str(k)
		if v == nil {
			return nil, nil
		}
		t, err := time.Parse(time.DateOnly, *v)
		if err != nil {
			return nil, engine.InvalidCode("validation.date_invalid", k, "data non valida")
		}
		return &t, nil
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
	err = portalsql.New(tx).UpdatePortalDemand(ctx, portalsql.UpdatePortalDemandParams{ElementID: elementID,
		SetUnit: has("requesting_unit_id"), Unit: unit, SetDriver: has("driver"), Driver: driver, SetMandatory: has("is_mandatory"), Mandatory: mandatory,
		SetDeadline: has("regulatory_deadline") || has("is_mandatory"), Deadline: deadline, SetDesired: has("desired_date"), Desired: desired})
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
	dv, err := portalsql.New(tx).DemandShownValues(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	unit, driver, mandatory, deadline, desired := dv.Name, dv.Driver, dv.IsMandatory, dv.RegulatoryDeadline, dv.DesiredDate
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
	rows, err := portalsql.New(tx).PortalDrafts(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]Draft, len(rows))
	for i, r := range rows {
		if out[i], err = draftOf(r); err != nil {
			return nil, err
		}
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

type DraftInput struct {
	Entry string `json:"entry"`
	Type  string `json:"type"`
	Title string `json:"title"`
	// Data: i dati del modulo, con i campi personalizzati della voce (chiavi non note al codice).
	Data map[string]any `json:"data"`
	Step int            `json:"step"`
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
	raw, err := s.prepareDraft(ctx, tx, actor, &in)
	if err != nil {
		return nil, err
	}
	q := portalsql.New(tx)
	if id, err = storeDraft(ctx, q, actor, id, in, raw); err != nil {
		return nil, err
	}
	row, err := q.DraftByID(ctx, id)
	if err != nil {
		return nil, err
	}
	d, err := draftOf(portalsql.PortalDraftsRow(row))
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
	n, err := portalsql.New(tx).DeleteDraft(ctx, portalsql.DeleteDraftParams{ID: id, MemberID: actor.MemberID})
	if err != nil {
		return err
	}
	if n == 0 {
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
	q := portalsql.New(tx)
	row, err := q.DraftToSubmit(ctx, portalsql.DraftToSubmitParams{ID: id, MemberID: actor.MemberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d, err := draftOf(portalsql.PortalDraftsRow(row))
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
	if err := s.requireFactsOnSend(ctx, tx, entry, d, pt, desc); err != nil {
		return nil, err
	}
	el, err := s.createFromDraft(ctx, tx, actor, dm, d, pt, fields, desc)
	if err != nil {
		return nil, err
	}
	if el, err = s.sendFirstTransition(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if err := attachDraftFiles(ctx, tx, actor, id, el.ID); err != nil {
		return nil, err
	}
	if err := q.DeleteSubmittedDraft(ctx, id); err != nil {
		return nil, err
	}
	if err := s.route(ctx, tx, actor, el, entry.Form.Routes); err != nil {
		return nil, err
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, d.Data); err != nil {
		return nil, err
	}
	return el, audit.AppendPayload(ctx, tx, audit.Event{Action: "portal.submit", EntityType: d.Type, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: entry.Key})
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
	rows, err := portalsql.New(tx).SimilarRequests(ctx, portalsql.SimilarRequestsParams{MemberID: actor.MemberID, CanRead: actor.Has(rbac.ElementRead),
		Words: words, Need: int32(need)})
	if err != nil {
		return nil, err
	}
	out := make([]SimilarRequest, len(rows))
	for i, r := range rows {
		out[i] = SimilarRequest(r)
	}
	return out, nil
}

// unitsFor: le unità richiedenti e quella della persona. La radice dell'albero (l'azienda intera) non è un'unità
// richiedente: si esclude se ha unità sotto.
func (s *Service) unitsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]NamedField, string, error) {
	// Nell'elenco non entrano team e programmi né l'azienda intera (la radice, o una società quando ci sono reparti
	// veri): chi chiede indica l'unità che ha il bisogno.
	q := portalsql.New(tx)
	rows, err := q.RequestingUnits(ctx)
	if err != nil {
		return nil, "", err
	}
	units := namedFields(rows, func(r portalsql.RequestingUnitsRow) NamedField { return NamedField(r) })
	mine := ""
	if actor.MemberID != "" {
		mine, err = q.MemberUnit(ctx, actor.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", err
		}
		// Senza un'appartenenza, l'unità che dirige (se è una sola) è quella giusta.
		if mine == "" {
			led, err := q.LedUnits(ctx, actor.MemberID)
			if err != nil {
				return nil, "", err
			}
			if led.Units == 1 && slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == led.FirstID }) {
				mine = led.FirstID
			}
		}
		// Altrimenti l'unità della sua ultima richiesta: chi chiede lo fa quasi sempre per la stessa.
		if mine == "" {
			last, err := q.LastRequestUnit(ctx, actor.MemberID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, "", err
			}
			if id := sqlval.Deref(last); slices.ContainsFunc(units, func(u NamedField) bool { return u.Key == id }) {
				mine = id
			}
		}
	}
	return units, mine, nil
}

// cleanPhaseTexts toglie i testi vuoti e rifiuta quelli oltre il limite, perché il portale li mostra interi.
func cleanPhaseTexts(in map[string]string) (map[string]string, error) {
	clean := map[string]string{}
	for k, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			if len(v) > 500 {
				return nil, engine.TooLong("phase_texts", 500, "fase «%s»: testo troppo lungo (massimo 500 caratteri)", k)
			}
			clean[k] = v
		}
	}
	return clean, nil
}

// cleanPortalTypes controlla ogni tipo esposto (non ripetuto, esistente, con campi e dati suoi) prima di salvarlo.
func (s *Service) cleanPortalTypes(ctx context.Context, tx pgx.Tx, in []PortalType) ([]PortalType, error) {
	out := []PortalType{}
	seen := map[string]bool{}
	for _, t := range in {
		if seen[t.Type] {
			return nil, engine.InvalidParams("validation.report.portal_type_repeated", "types", map[string]any{"type": t.Type}, "tipo «%s» ripetuto", t.Type)
		}
		seen[t.Type] = true
		t, err := s.cleanPortalType(ctx, tx, t)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// cleanPortalType controlla un solo tipo esposto: esiste, testi nei limiti, campi e dati noti per quel tipo.
func (s *Service) cleanPortalType(ctx context.Context, tx pgx.Tx, t PortalType) (PortalType, error) {
	info, err := engine.LoadType(ctx, tx, t.Type)
	if errors.Is(err, engine.ErrNotFound) {
		return t, engine.NotFound("types", "", "tipo «%s» inesistente", t.Type)
	}
	if err != nil {
		return t, err
	}
	fields, err := s.typeFieldKeys(ctx, tx, t.Type)
	if err != nil {
		return t, err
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
		return t, engine.InvalidParams("validation.report.portal_type_text_limits", "types", map[string]any{"type": t.Type}, "tipo «%s»: nome fino a 80 caratteri, descrizione fino a 400", t.Type)
	}
	if t.Fields == nil {
		t.Fields = []string{}
	}
	for _, f := range t.Fields {
		if !known[f] {
			return t, engine.InvalidParams("validation.report.portal_field_not_of_type", "types", map[string]any{"field": f, "type": t.Type}, "il campo «%s» non è del tipo «%s»", f, t.Type)
		}
	}
	if t.Standard == nil {
		t.Standard = []string{}
	}
	for _, f := range t.Standard {
		if !standardKnown(f) || t.Type != requestType {
			return t, engine.InvalidParams("validation.report.portal_data_unavailable", "types", map[string]any{"field": f, "type": t.Type}, "dato «%s» non disponibile per il tipo «%s»", f, t.Type)
		}
	}
	return t, nil
}

// syncPortalTypes allinea portal_enabled ai tipi esposti e alle voci del catalogo salvate.
func (s *Service) syncPortalTypes(ctx context.Context, tx pgx.Tx, out []PortalType) error {
	keys := make([]string, 0, len(out))
	for _, t := range out {
		keys = append(keys, t.Type)
	}
	if entries, _, err := s.storedEntries(ctx, tx); err == nil {
		for _, e := range entries {
			keys = append(keys, e.Type)
		}
	}
	return portalsql.New(tx).SyncPortalTypes(ctx, keys)
}

// prepareDraft controlla voce, tipo e dimensioni della bozza e ne dà i dati già in JSON; normalizza `in` sul posto.
func (s *Service) prepareDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, in *DraftInput) ([]byte, error) {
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
	return raw, nil
}

// storeDraft inserisce la bozza (senza id) o aggiorna quella del membro; restituisce l'id della bozza scritta.
func storeDraft(ctx context.Context, q *portalsql.Queries, actor engine.Actor, id string, in DraftInput, raw []byte) (string, error) {
	// Senza id nasce una bozza nuova, anche se la persona ne ha già una della stessa voce: il portale
	// chiede prima se riprenderla (migrazione 0200).
	if id == "" {
		n, err := q.CountDrafts(ctx, actor.MemberID)
		if err != nil {
			return "", err
		}
		if n >= 50 {
			return "", engine.InvalidCode("validation.report.portal_drafts_limit", "drafts", "hai già 50 bozze: inviane o eliminane qualcuna")
		}
		id = db.NewID()
		if err := q.InsertDraft(ctx, portalsql.InsertDraftParams{ID: id, MemberID: actor.MemberID, EntryKey: in.Entry, TypeKey: in.Type,
			Title: strings.TrimSpace(in.Title), Data: raw, Step: in.Step}); err != nil {
			return "", err
		}
		return id, nil
	}
	if !uuidOK(id) {
		return "", engine.ErrNotFound
	}
	n, err := q.UpdateDraft(ctx, portalsql.UpdateDraftParams{ID: id, MemberID: actor.MemberID, EntryKey: in.Entry, TypeKey: in.Type,
		Title: strings.TrimSpace(in.Title), Data: raw, Step: in.Step})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", engine.ErrNotFound
	}
	return id, nil
}

// requireFactsOnSend esige descrizione e unità richiedente se il processo in vigore le chiede all'invio.
func (s *Service) requireFactsOnSend(ctx context.Context, tx pgx.Tx, entry *Entry, d Draft, pt PortalType, desc string) error {
	need, err := s.eng.FactsRequiredOnSend(ctx, tx, d.Type)
	if err != nil {
		return err
	}
	if need["description"] && strings.TrimSpace(desc) == "" {
		return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": entryDescLabel(entry)}, "il campo «%s» è obbligatorio", entryDescLabel(entry))
	}
	if unit, _ := d.Data["requesting_unit_id"].(string); need["unit"] && slices.Contains(pt.Standard, "requesting_unit_id") && strings.TrimSpace(unit) == "" {
		return engine.InvalidParams("validation.portal.field_required", "fields", map[string]any{"field": "Unità richiedente"}, "il campo «%s» è obbligatorio", "Unità richiedente")
	}
	return nil
}

// createFromDraft crea l'elemento della bozza: una richiesta di demand con i dati standard, oppure l'elemento del suo tipo.
func (s *Service) createFromDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, dm *demand.Service, d Draft, pt PortalType, fields map[string]any, desc string) (*engine.Element, error) {
	var el *engine.Element
	var err error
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
		return el, nil
	}
	space, err := portalsql.New(tx).SpaceForType(ctx, d.Type)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidParams("validation.report.portal_type_no_space", "type", map[string]any{"type": d.Type}, "nessuno spazio accoglie il tipo «%s»", d.Type)
	}
	if err != nil {
		return nil, err
	}
	return s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: space, TypeKey: d.Type, Title: d.Title, BodyText: desc, Fields: fields})
}

// sendFirstTransition invia la richiesta: il primo passaggio disponibile verso una fase non annullata.
func (s *Service) sendFirstTransition(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*engine.Element, error) {
	if el.StateCategory != "todo" {
		return el, nil
	}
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
	return el, nil
}

// editableEntry verifica che la richiesta sia di chi la modifica e ancora modificabile, e dà la voce di catalogo del suo tipo.
func (s *Service) editableEntry(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*Entry, bool, error) {
	mine, err := portalsql.New(tx).IsRequester(ctx, portalsql.IsRequesterParams{ElementID: el.ID, MemberID: actor.MemberID})
	if err != nil {
		return nil, false, err
	}
	if !mine {
		return nil, false, engine.ErrNotFound
	}
	canEdit, wasSent, err := s.canEditFromPortal(ctx, tx, actor, el)
	if err != nil {
		return nil, false, err
	}
	if !canEdit {
		return nil, false, engine.InvalidCode("validation.portal.edit_not_draft", "state", "la richiesta si modifica dal portale solo finché non è presa in carico")
	}
	entry, err := s.entryForType(ctx, tx, actor, el.TypeKey)
	if err != nil {
		return nil, false, err
	}
	if entry == nil {
		return nil, false, engine.InvalidCode("validation.report.portal_type_gone", "type", "tipo di richiesta non più disponibile nel portale")
	}
	return entry, wasSent, nil
}

// writePortalEdit controlla i dati come all'invio e li scrive su richiesta, dati della domanda e sponsor, poi registra la modifica.
func (s *Service) writePortalEdit(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, entry *Entry, in PortalEditInput) error {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	if raw, _ := json.Marshal(in.Data); len(raw) > maxDraftBytes {
		return engine.InvalidCode("validation.report.portal_draft_too_big", "data", "richiesta troppo grande")
	}
	d := Draft{Entry: entry.Key, Type: entry.Type, Title: title, Data: in.Data}
	fields, err := s.checkEntryData(ctx, tx, entry, d)
	if err != nil {
		return err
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
		return err
	}
	if el.TypeKey == requestType && len(pt.Standard) > 0 {
		if err := writePortalDemand(ctx, tx, el.ID, pt.Standard, in.Data); err != nil {
			return err
		}
	}
	if err := s.applySponsor(ctx, tx, actor, el, entry.Form.Sponsor, in.Data); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "portal.edit", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, entryAudit{Entry: entry.Key})
}

// portalView raccoglie ciò che i passi di PortalRequest si passano: la richiesta, le fasi del suo percorso e la vista che si sta costruendo.
type portalView struct {
	s           *Service
	tx          pgx.Tx
	actor       engine.Actor
	el          *engine.Element
	q           *portalsql.Queries
	ps          *PortalSettings
	entries     []Entry
	out         *PortalRequest
	main        []string
	cur         int
	desc        map[string]string
	onlyDecides bool
}

// portalAccess dice se la richiesta è «sua» per il portale e se la può solo leggere o decidere; l'ordine delle letture decide quale errore esce.
func (s *Service) portalAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (onlyDecides bool, myRole string, err error) {
	// Chi non può aprire richieste (il Lettore) non ha richieste «sue» nel portale, ma se deve decidere un passo
	// di approvazione la richiesta la apre comunque: sotto, solo dal lato di chi decide.
	portale := canPortal(actor)
	var mine bool
	q := portalsql.New(tx)
	if portale {
		if mine, err = q.IsMineInPortal(ctx, portalsql.IsMineInPortalParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
	}
	// Sponsor e referente di business: la richiesta la leggono nel portale, di sola lettura come chi decide.
	if !mine && portale {
		if myRole, err = q.ReadOnlyRole(ctx, portalsql.ReadOnlyRoleParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
		if myRole != "" {
			mine, onlyDecides = true, true
		}
	}
	// Anche chi deve decidere (o ha deciso) un passo di approvazione sulla richiesta, come lo sponsor che non
	// l'ha aperta, la apre dal portale: ci trova il riquadro «Tocca a te decidere», e
	// dopo la decisione la pagina non sparisce. Non ne guadagna altro: i passaggi di fase e la modifica
	// restano di chi l'ha aperta.
	if !mine {
		if mine, err = q.DecidesOnRequest(ctx, portalsql.DecidesOnRequestParams{ElementID: el.ID, MemberID: actor.MemberID}); err != nil {
			return false, "", err
		}
		if !mine {
			if !portale {
				return false, "", engine.ErrForbidden
			}
			return false, "", engine.ErrNotFound
		}
		onlyDecides = true
	}
	return onlyDecides, myRole, nil
}

// begin carica impostazioni e fasi del percorso e apre la vista con il testo della fase corrente.
func (v *portalView) begin(ctx context.Context, myRole string) (err error) {
	el := v.el
	if v.ps, v.entries, err = v.s.loadPortal(ctx, v.tx); err != nil {
		return err
	}
	v.out = &PortalRequest{ID: el.ID, Key: el.Key, Title: el.Title, Description: el.BodyText, TypeName: el.TypeName,
		Phase: el.State, Category: el.StateCategory, CreatedAt: el.CreatedAt, UpdatedAt: el.UpdatedAt,
		Path: []PathStep{}, FollowedBy: []Person{}, Data: []LabelValue{}, Actions: []Action{}, Asks: []DocAsk{}, Clarifications: []Clarification{}, MyRole: myRole}
	phases, _, err := v.s.eng.Phases(ctx, v.tx, el)
	if err != nil {
		return err
	}
	v.desc = map[string]string{}
	if el.ProcessVersionID != nil {
		if v.desc, err = versionDescriptions(ctx, v.tx, *el.ProcessVersionID); err != nil {
			return err
		}
	}
	v.out.Text = plainText(v.ps, el.State, v.desc[el.State])
	// Chi legge una bozza senza averla aperta (sponsor, referente) non può modificarla né inviarla.
	if v.onlyDecides && v.out.Text == defaultPhaseTexts["Bozza"] {
		v.out.Text = draftReadOnly
	}
	for _, p := range phases {
		if !p.OffPath {
			v.main = append(v.main, p.Name)
		}
	}
	v.cur = slices.Index(v.main, el.State)
	return nil
}

// conclusion legge come è finita una richiesta conclusa o respinta e restituisce la fase in cui si è fermata (-1 se non vale).
func (v *portalView) conclusion(ctx context.Context, actor engine.Actor, entered map[string]time.Time) (stoppedAt int, err error) {
	el, out, main := v.el, v.out, v.main
	stoppedAt = -1
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		return stoppedAt, nil
	}
	if out.Outcome, err = lastOutcome(ctx, v.tx, el); err != nil {
		return -1, err
	}
	if v.cur < 0 && out.Outcome != nil && el.StateCategory == "cancelled" {
		stoppedAt = slices.Index(main, out.Outcome.From)
		// Respinta da una fase fuori percorso («Da ridecidere»): si è fermata nell'ultima fase del percorso in cui è
		// entrata. È quella che si dice, perché la lista dei passi non ha l'altra.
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
		if out.Delivered, err = deliveredOf(ctx, v.tx, el.ID); err != nil {
			return -1, err
		}
	}
	if el.StateCategory == "cancelled" {
		if out.ContinuesIn, err = continuesIn(ctx, v.tx, actor, el, out.Outcome); err != nil {
			return -1, err
		}
	}
	return stoppedAt, nil
}

// buildPath segna ogni passo del percorso come fatto, corrente, fermato o da fare, con la data in cui è entrato.
func (v *portalView) buildPath(entered map[string]time.Time, stoppedAt int) {
	main, cur, out := v.main, v.cur, v.out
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
}

// buildNextStep scrive in parole semplici che cosa succede alla richiesta dopo la fase corrente.
func (v *portalView) buildNextStep() {
	el, out, main, cur := v.el, v.out, v.main, v.cur
	switch {
	case el.StateCategory == "done" || el.StateCategory == "cancelled":
		out.NextStep = "Nessuno: la richiesta è conclusa."
	// «Inviala» vale per la richiesta del richiedente; per un progetto (o altro) si dice la fase che viene
	// e cosa vi succede, come per le fasi successive.
	case cur == 0 && el.StateCategory == "todo" && len(main) > 1 && el.TypeKey == demand.TypeKey:
		if v.onlyDecides {
			out.NextStep = "Quando è completa, la invierà chi l'ha aperta: passerà a «" + portalPhaseName(main[1]) + "»."
		} else {
			out.NextStep = "Quando è completa, inviala: passerà a «" + portalPhaseName(main[1]) + "»."
		}
	case cur >= 0 && cur+1 < len(main):
		nx := main[cur+1]
		t := plainText(v.ps, nx, v.desc[nx])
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
}

// followers elenca chi segue la richiesta: demand manager, project manager, PMO (persone o gruppi).
func (v *portalView) followers(ctx context.Context) error {
	followers, err := v.q.Followers(ctx, v.el.ID)
	if err != nil {
		return err
	}
	for _, f := range followers {
		if f.Name == "" {
			continue
		}
		group := sqlval.Deref(f.GroupID)
		p := Person{Role: f.Role, Name: f.Name, Contacts: []Contact{}, Group: group != ""}
		if group != "" {
			// Di un gruppo si indicano alcune persone da cui farsi rispondere («chi chiamo?»).
			if p.Contacts, err = groupContacts(ctx, v.tx, group, 3); err != nil {
				return err
			}
		} else {
			p.Contacts = []Contact{{Name: f.Name, Email: f.Email}}
		}
		v.out.FollowedBy = append(v.out.FollowedBy, p)
	}
	return nil
}

// offeredFormFields elenca i campi del processo che un modulo del catalogo chiede al richiedente.
func offeredFormFields(entries []Entry, typeKey string) map[string]bool {
	// Con le voci del catalogo salvate, il richiedente rivede solo i campi che un modulo gli chiede: gli altri
	// (tipo di intervento, programma, stream…) li scrive chi lavora la richiesta.
	offered := map[string]bool{}
	for _, e := range entries {
		if e.Type != typeKey {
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
	return offered
}

// fieldsWrittenByOthers elenca i campi scritti solo da chi lavora la richiesta, non da chi l'ha aperta.
func (v *portalView) fieldsWrittenByOthers(ctx context.Context) (map[string]bool, error) {
	// Se un campo era vuoto e la prima persona a scriverlo non è chi l'ha aperta (e chi l'ha aperta non lo ha mai
	// toccato), il valore è di chi la segue, non suo.
	byOthers := map[string]bool{}
	written, err := v.q.FieldsWrittenByOthers(ctx, portalsql.FieldsWrittenByOthersParams{ElementID: v.el.ID, ReporterID: v.el.ReporterID})
	if err != nil {
		return nil, err
	}
	for _, fk := range written {
		byOthers[strings.TrimPrefix(sqlval.Deref(fk), "fields.")] = true
	}
	return byOthers, nil
}

// requesterData riporta i dati inseriti dal richiedente (solo i campi che il portale gli mostra).
func (v *portalView) requesterData(ctx context.Context) error {
	el, out := v.el, v.out
	var pt *PortalType
	for i := range v.ps.Types {
		if v.ps.Types[i].Type == el.TypeKey {
			pt = &v.ps.Types[i]
		}
	}
	if pt == nil {
		return nil
	}
	if el.TypeKey == requestType {
		if err := v.s.standardValues(ctx, v.tx, el.ID, pt.Standard, &out.Data); err != nil {
			return err
		}
	}
	views, err := v.s.eng.FieldViews(ctx, v.tx, el)
	if err != nil {
		return err
	}
	offered := offeredFormFields(v.entries, el.TypeKey)
	byOthers, err := v.fieldsWrittenByOthers(ctx)
	if err != nil {
		return err
	}
	for _, key := range pt.Fields {
		if len(v.entries) > 0 && !offered[key] {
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
	return nil
}

// actions elenca i passaggi che il richiedente può fare da qui (inviare la bozza, ritirarla) e il sollecito.
func (v *portalView) actions(ctx context.Context) (err error) {
	el, out := v.el, v.out
	var trs []engine.TransitionView
	if !v.onlyDecides {
		if trs, err = v.s.eng.Available(ctx, v.tx, v.actor, el); err != nil {
			return err
		}
	}
	// «Non mi serve più»: sempre presente finché la richiesta è aperta; ritira subito dove il processo lo
	// lascia fare, altrimenti chiede la chiusura. I passaggi verso una fase annullata escono dall'elenco.
	if !v.onlyDecides && canPortal(v.actor) {
		if out.Withdraw, trs, err = v.s.withdrawInfo(ctx, v.tx, el, trs); err != nil {
			return err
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
	if !v.onlyDecides && canPortal(v.actor) && el.TypeKey == requestType && el.StateCategory != "done" && el.StateCategory != "cancelled" &&
		!(v.cur == 0 && el.StateCategory == "todo") {
		if out.Nudge, err = nudgeInfo(ctx, v.tx, v.actor, el.ID); err != nil {
			return err
		}
	}
	return nil
}

// tail aggiunge ritorni, chiarimenti, documenti richiesti e la nota sullo sponsor, in questo ordine di letture.
func (v *portalView) tail(ctx context.Context) (err error) {
	el, out := v.el, v.out
	if out.Returned, err = lastReturn(ctx, v.tx, v.actor, el); err != nil {
		return err
	}
	if out.Returned != nil && out.Returned.Kind == "back" && (v.cur != 0 || v.onlyDecides) {
		out.Returned.Kind = "outcome"
	}
	if out.Clarifications, err = clarifications(ctx, v.tx, el.ID); err != nil {
		return err
	}
	out.CanAnswer = !v.onlyDecides
	// Una richiesta conclusa o respinta non chiede più documenti a nessuno.
	if el.StateCategory != "done" && el.StateCategory != "cancelled" {
		if out.Asks, err = requestDocs(ctx, v.tx, v.actor, el.ID); err != nil {
			return err
		}
	}
	draft := v.cur == 0 && el.StateCategory == "todo" && len(v.main) > 1 && el.TypeKey == demand.TypeKey
	out.NextAsk = nextAsk(v.ps, v.main, v.cur, v.desc, out.Asks, el.StateCategory, draft, v.onlyDecides)
	if el.TypeKey == requestType && el.StateCategory != "done" && el.StateCategory != "cancelled" {
		return v.sponsorNote(ctx)
	}
	return nil
}

// sponsorNote dice chi indicherà lo sponsor, finché manca: il demand manager che segue la richiesta, se c'è.
func (v *portalView) sponsorNote(ctx context.Context) error {
	sp, err := v.q.SponsorState(ctx, v.el.ID)
	if err != nil {
		return err
	}
	dm, dmGroup := sp.Manager, sp.ManagerGroup
	if !sp.HasSponsor {
		switch {
		case dm != "":
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà " + dm + " (demand manager) durante la valutazione."
		case dmGroup != "":
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il gruppo «" + dmGroup + "» durante la valutazione."
		default:
			v.out.SponsorNote = "Lo sponsor non è ancora indicato: lo indicherà il demand manager durante la valutazione."
		}
	}
	return nil
}
