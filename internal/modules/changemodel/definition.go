package changemodel

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// ModelWindow è la finestra in cui un change del modello si può eseguire: stesso formato della finestra di
// rilascio del gate, senza i blocchi.
type ModelWindow struct {
	Days     []int  `json:"days"` // 1 = lunedì … 7 = domenica; vuoto = tutti
	From     string `json:"from"` // HH:MM
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

// Definition è ciò che un modello dice: la condizione, la finestra, la scadenza, il campione e l'eventuale
// proposta di revoca.
type Definition struct {
	Condition  string       `json:"condition"`
	Window     *ModelWindow `json:"window"`
	ValidUntil *string      `json:"valid_until"` // AAAA-MM-GG
	SampleRate int          `json:"sample_rate"` // percentuale dei change del modello da rivedere a campione

	RevokeProposedAt *time.Time `json:"revoke_proposed_at"`
	RevokeReason     *string    `json:"revoke_reason"`
	RevokeIncidentID *string    `json:"revoke_incident_id"`
	RevokeProposedBy *string    `json:"revoke_proposed_by"`
}

func readDefinition(ctx context.Context, tx pgx.Tx, elementID string) (*Definition, error) {
	var d Definition
	var win []byte
	err := tx.QueryRow(ctx, `select condition, window_spec, to_char(valid_until, 'YYYY-MM-DD'), sample_rate, revoke_proposed_at, revoke_reason,
		revoke_incident_id::text, revoke_proposed_by::text from ext_change_model where element_id::text = $1`, elementID).Scan(
		&d.Condition, &win, &d.ValidUntil, &d.SampleRate, &d.RevokeProposedAt, &d.RevokeReason, &d.RevokeIncidentID, &d.RevokeProposedBy)
	if err != nil {
		return nil, err
	}
	if len(win) > 0 && string(win) != "null" {
		d.Window = &ModelWindow{}
		if err := json.Unmarshal(win, d.Window); err != nil {
			return nil, err
		}
	}
	return &d, nil
}

// DefinitionInput è la modifica della definizione: i campi assenti restano come sono.
type DefinitionInput struct {
	Condition  *string      `json:"condition"`
	Window     *ModelWindow `json:"window"`
	ClearWin   bool         `json:"clear_window"`
	ValidUntil *string      `json:"valid_until"` // "" toglie la scadenza
	SampleRate *int         `json:"sample_rate"`
}

func parseHHMM(field, v string) (int, error) {
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, engine.InvalidCode("validation.cab.window_invalid", field, "l'orario non è valido (HH:MM)")
	}
	return t.Hour()*60 + t.Minute(), nil
}

// normalize controlla la finestra e le dà i valori predefiniti.
func (w *ModelWindow) normalize() error {
	if w.Timezone == "" {
		w.Timezone = "Europe/Rome"
	}
	if _, err := time.LoadLocation(w.Timezone); err != nil {
		return engine.InvalidCode("validation.cab.window_invalid", "window", "il fuso orario non esiste")
	}
	if w.From == "" {
		w.From = "00:00"
	}
	if w.To == "" {
		w.To = "00:00"
	}
	if _, err := parseHHMM("window", w.From); err != nil {
		return err
	}
	if _, err := parseHHMM("window", w.To); err != nil {
		return err
	}
	days := []int{}
	for _, d := range w.Days {
		if d < 1 || d > 7 {
			return engine.InvalidCode("validation.cab.window_invalid", "window", "i giorni vanno da 1 (lunedì) a 7 (domenica)")
		}
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	w.Days = days
	return nil
}

var dayNames = map[int]string{1: "lunedì", 2: "martedì", 3: "mercoledì", 4: "giovedì", 5: "venerdì", 6: "sabato", 7: "domenica"}

// Text è la finestra a parole, per i motivi e per l'interfaccia.
func (w *ModelWindow) Text() string {
	days := "tutti i giorni"
	if len(w.Days) > 0 && len(w.Days) < 7 {
		names := make([]string, len(w.Days))
		for i, d := range w.Days {
			names[i] = dayNames[d]
		}
		days = strings.Join(names, ", ")
		if len(w.Days) > 2 {
			contiguous := true
			for i := 1; i < len(w.Days); i++ {
				contiguous = contiguous && w.Days[i] == w.Days[i-1]+1
			}
			if contiguous {
				days = dayNames[w.Days[0]] + "–" + dayNames[w.Days[len(w.Days)-1]]
			}
		}
	}
	if w.From == w.To {
		return days
	}
	return days + " " + w.From + "–" + w.To
}

// contains: l'istante cade nella finestra.
func (w *ModelWindow) contains(at time.Time) bool {
	loc, err := time.LoadLocation(w.Timezone)
	if err != nil {
		loc = time.UTC
	}
	t := at.In(loc)
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	if len(w.Days) > 0 && !slices.Contains(w.Days, wd) {
		return false
	}
	a, _ := parseHHMM("", w.From)
	b, _ := parseHHMM("", w.To)
	cur := t.Hour()*60 + t.Minute()
	switch {
	case a == b:
		return true
	case a > b: // a cavallo della mezzanotte
		return cur >= a || cur < b
	default:
		return cur >= a && cur < b
	}
}

// ValidateCondition controlla la condizione: la sintassi del linguaggio delle regole e, se il tipo change
// c'è e chi scrive può vederne i fatti, che i fatti citati esistano.
func (s *Service) ValidateCondition(ctx context.Context, tx pgx.Tx, actor engine.Actor, src string) (engine.Condition, error) {
	src = strings.TrimSpace(src)
	if len(src) > 4000 {
		return engine.Condition{}, engine.TooLong("condition", 4000, "la condizione è troppo lunga")
	}
	c, err := engine.ParseCondition(src)
	if err != nil {
		return c, engine.InvalidParams("validation.cab.condition_invalid", "condition", map[string]any{"detail": err.Error()}, "la condizione non è valida: %s", err.Error())
	}
	facts, err := s.eng.FactsOfType(ctx, tx, actor, ChangeType)
	if err != nil {
		// Senza il tipo change o senza il permesso di vedere i fatti si controlla solo la sintassi.
		return c, nil
	}
	known := map[string]bool{}
	for _, f := range facts {
		known[strings.ToLower(f.Key)] = true
	}
	for _, k := range c.Keys() {
		if !known[strings.ToLower(k)] && !strings.HasPrefix(strings.ToLower(k), "ruolo.") {
			return c, engine.InvalidParams("validation.cab.condition_unknown_fact", "condition", map[string]any{"fact": k},
				"la condizione cita «%s», che non è un dato dei change", k)
		}
	}
	return c, nil
}

// Preview dice «oggi vera per N change su M»: la forma è quella del costruttore di condizioni (matched,
// total, truncated, items), così l'interfaccia lo usa come conteggio.
type Preview struct {
	OK        bool          `json:"ok"`
	Error     string        `json:"error,omitempty"`
	Matched   int           `json:"matched"`
	Total     int           `json:"total"`
	Truncated bool          `json:"truncated,omitempty"`
	Items     []PreviewItem `json:"items"`
}

// PreviewItem è un change per cui la condizione è vera.
type PreviewItem struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

const previewCap = 500

// PreviewCondition valuta la condizione sugli elementi del tipo indicato (i change, se vuoto), al massimo 500.
// Una condizione non valida non è un errore della richiesta: la risposta dice perché (ok falso).
func (s *Service) PreviewCondition(ctx context.Context, tx pgx.Tx, actor engine.Actor, condition, typeKey string) (*Preview, error) {
	if typeKey == "" {
		typeKey = ChangeType
	}
	p := &Preview{Items: []PreviewItem{}}
	c, err := s.ValidateCondition(ctx, tx, actor, condition)
	if err != nil {
		var ve *engine.ValidationError
		if errors.As(err, &ve) {
			p.Error = ve.Msg
			return p, nil
		}
		return nil, err
	}
	p.OK = true
	rows, err := tx.Query(ctx, `select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		where t.key = $1 and e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		order by e.number desc limit $2`, typeKey, previewCap+1)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(ids) > previewCap {
		ids, p.Truncated = ids[:previewCap], true
	}
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		p.Total++
		f, err := s.eng.ElementFacts(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		if c.Eval(f) {
			p.Matched++
			if len(p.Items) < 5 {
				p.Items = append(p.Items, PreviewItem{Key: el.Key, Title: el.Title})
			}
		}
	}
	return p, nil
}

// writeDefinition scrive la definizione (solo il modello in bozza).
func (s *Service) writeDefinition(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, in DefinitionInput) error {
	if in.Condition != nil {
		if _, err := s.ValidateCondition(ctx, tx, actor, *in.Condition); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update ext_change_model set condition = $2 where element_id::text = $1`, elementID, strings.TrimSpace(*in.Condition)); err != nil {
			return err
		}
	}
	switch {
	case in.ClearWin:
		if _, err := tx.Exec(ctx, `update ext_change_model set window_spec = null where element_id::text = $1`, elementID); err != nil {
			return err
		}
	case in.Window != nil:
		w := *in.Window
		if err := w.normalize(); err != nil {
			return err
		}
		raw, _ := json.Marshal(w)
		if _, err := tx.Exec(ctx, `update ext_change_model set window_spec = $2::jsonb where element_id::text = $1`, elementID, string(raw)); err != nil {
			return err
		}
	}
	if in.ValidUntil != nil {
		v := strings.TrimSpace(*in.ValidUntil)
		if v != "" {
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return engine.DateInvalid("valid_until", "la scadenza non è una data (AAAA-MM-GG)")
			}
		}
		if _, err := tx.Exec(ctx, `update ext_change_model set valid_until = nullif($2, '')::date where element_id::text = $1`, elementID, v); err != nil {
			return err
		}
	}
	if in.SampleRate != nil {
		if *in.SampleRate < 0 || *in.SampleRate > 100 {
			return engine.OutOfRange("sample_rate", 0, 100, "la percentuale a campione va da 0 a 100")
		}
		if _, err := tx.Exec(ctx, `update ext_change_model set sample_rate = $2 where element_id::text = $1`, elementID, *in.SampleRate); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) audited(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "change_model", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

// Window è la finestra del modello, per chi la deve far rispettare altrove (il cancello di rilascio): giorni
// (1 = lunedì), orari «HH:MM», fuso. ok è falso se il modello non esiste o non ha una finestra.
func Window(ctx context.Context, tx pgx.Tx, modelKey string) (days []int, from, to, tz string, ok bool, err error) {
	id, err := ResolveModel(ctx, tx, modelKey)
	if noModel(err) {
		return nil, "", "", "", false, nil
	}
	if err != nil {
		return nil, "", "", "", false, err
	}
	d, err := readDefinition(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", "", "", false, nil
	}
	if err != nil {
		return nil, "", "", "", false, err
	}
	if d.Window == nil {
		return nil, "", "", "", false, nil
	}
	return d.Window.Days, d.Window.From, d.Window.To, d.Window.Timezone, true, nil
}
