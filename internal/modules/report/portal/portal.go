package portal

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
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

// PortalSettings è la configurazione del portale del richiedente: testo di benvenuto, tipi di richiesta
// esposti e testi in parole semplici delle fasi. I campi Available, Standard e Phases sono solo di lettura e
// servono alla pagina di configurazione.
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

// AvailableType è un tipo di richiesta che si può esporre nel portale, con i suoi campi personalizzati.
type AvailableType struct {
	Key    string       `json:"key"`
	Name   string       `json:"name"`
	Fields []NamedField `json:"fields"`
}

// NamedField è una coppia chiave e nome leggibile (un campo, un ruolo, un team, un gruppo o un'unità) per le
// scelte della configurazione del portale.
type NamedField struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// PhaseText è una fase del processo con la descrizione del processo e il testo semplice di prodotto, tra cui
// la configurazione del portale può scegliere il testo che il richiedente legge.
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
	views, err := s.Eng.TypeFields(ctx, tx, typeKey)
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
				if kn.Key == core.RequestType {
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
	if t, err := engine.LoadType(ctx, tx, core.RequestType); err == nil {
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

// PortalSettingsInput è la modifica delle impostazioni del portale: valgono solo i campi presenti (non nil).
type PortalSettingsInput struct {
	Welcome    *string            `json:"welcome"`
	Types      *[]PortalType      `json:"types"`
	PhaseTexts *map[string]string `json:"phase_texts"`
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
		if !standardKnown(f) || t.Type != core.RequestType {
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
