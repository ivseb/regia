package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/planning"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Chiavi dei tipi di elemento che i report leggono.
const (
	ProjectType = "project"
	RequestType = "business_request"
	ImpactType  = "impact"
	ReviewType  = "review"
)

// Service è il modulo degli status report, del cruscotto di portafoglio e del portale del richiedente. I campi
// funzione sono agganci dei moduli dei progetti, collegati dal server; se mancano, il report resta quello
// della sola richiesta.
type Service struct {
	Eng  *engine.Service
	Plan *planning.Service
	Fin  *finance.Service
	// Now è l'orologio (sostituibile nei test).
	Now func() time.Time
	// Status report del progetto (projects.md): la fotografia viene dai numeri del
	// progetto (modulo projects), che il server collega qui; senza, il report resta della sola
	// richiesta. BudgetVisible dice se chi legge vede il budget del progetto.
	ProjectSnapshot      func(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, asOf time.Time) (*Snapshot, error)
	ProjectBudgetVisible func(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error)
	// PortalProject: l'avanzamento del progetto nato da una richiesta, per il portale (portal_project.go). Lo dà il
	// modulo dei progetti, collegato dal server: la vista da mostrare e l'id del progetto ("" se non c'è).
	PortalProject func(ctx context.Context, tx pgx.Tx, requestID string) (view any, projectID string, err error)
	// Catalogo delle misure degli indicatori (measures.go): si arricchisce con RegisterMeasure.
	MeasuresList *MeasureCatalog
}

// ---------------------------------------------------------------------------
// Data di oggi nel fuso del tenant (lo stesso del linguaggio di query: «oggi»).

// Clock è il giorno di oggi nel fuso dell'organizzazione: le scadenze dei report sono date, non istanti.
type Clock struct {
	Today time.Time // mezzanotte UTC del giorno locale: si confronta con le colonne date
	Loc   *time.Location
}

// Clock legge il fuso dell'organizzazione e dà il giorno di oggi in quel fuso; un fuso sconosciuto vale Roma.
func (s *Service) Clock(ctx context.Context, tx pgx.Tx) (Clock, error) {
	tz, err := reportsql.New(tx).TenantTimezone(ctx)
	if err != nil {
		return Clock{}, err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc, _ = time.LoadLocation("Europe/Rome")
	}
	n := s.Now().In(loc)
	return Clock{Today: time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC), Loc: loc}, nil
}

// StartOf è l'inizio del giorno d (AAAA-MM-GG) nel fuso del tenant, come «creata: d..» della query.
func (c Clock) StartOf(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, c.Loc)
}

// Day scrive una data nel formato AAAA-MM-GG delle risposte.
func Day(t time.Time) string { return t.Format(time.DateOnly) }

// DayPtr è Day per una data che può mancare.
func DayPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.DateOnly)
	return &s
}

// ParseDay legge una data AAAA-MM-GG; se non lo è, l'errore indica il campo.
func ParseDay(field, v string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return time.Time{}, engine.InvalidCode("validation.date_invalid", field, "data non valida (AAAA-MM-GG)")
	}
	return t, nil
}

// ---------------------------------------------------------------------------
// Periodicità

// Frequencies sono le periodicità ammesse per lo status report, con il nome che si mostra.
var Frequencies = map[string]string{"weekly": "settimanale", "biweekly": "ogni due settimane", "monthly": "mensile", "off": "nessuna"}

// AddPeriod è la data del report successivo.
func AddPeriod(t time.Time, freq string) time.Time {
	switch freq {
	case "weekly":
		return t.AddDate(0, 0, 7)
	case "monthly":
		return t.AddDate(0, 1, 0)
	default:
		return t.AddDate(0, 0, 14)
	}
}

// ---------------------------------------------------------------------------
// Impostazioni del tenant

// Indicator è un indicatore normativo del cruscotto: una query con un'etichetta.
type Indicator struct {
	Label string `json:"label"`
	Query string `json:"query"`
}

// Settings sono le impostazioni dei report dell'organizzazione: periodicità predefinita, giorni di preavviso
// del promemoria, fasi in cui il report è atteso e indicatori normativi del cruscotto. CanEdit vale per chi
// governa il portafoglio o amministra.
type Settings struct {
	Frequency    string      `json:"frequency"`
	ReminderDays int         `json:"reminder_days"`
	Phases       []string    `json:"phases"`
	Regulatory   []Indicator `json:"regulatory"`
	UpdatedAt    *time.Time  `json:"updated_at"`
	CanEdit      bool        `json:"can_edit"`
}

// defaultSettings: il report si fa nelle fasi con significato «approvata» ed «esecuzione» della richiesta.
func defaultSettings(ctx context.Context, tx pgx.Tx) Settings {
	return Settings{Frequency: "biweekly", ReminderDays: 2, Phases: []string{
		engine.PhaseNameByMeaning(ctx, tx, RequestType, engine.MeaningApproved, "Pianificazione"),
		engine.PhaseNameByMeaning(ctx, tx, RequestType, engine.MeaningExecution, "In esecuzione")},
		Regulatory: []Indicator{{"DORA", "DORA"}, {"NIS2", "NIS2"}}}
}

// GetSettings legge le impostazioni del tenant (quelle di default se mancano).
func GetSettings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	st := defaultSettings(ctx, tx)
	row, err := reportsql.New(tx).GetReportSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Frequency, st.ReminderDays, st.Phases, st.UpdatedAt = row.Frequency, int(row.ReminderDays), row.Phases, &row.UpdatedAt
	st.Regulatory = nil
	if err := json.Unmarshal(row.Regulatory, &st.Regulatory); err != nil {
		return st, err
	}
	if st.Phases == nil {
		st.Phases = []string{}
	}
	if st.Regulatory == nil {
		st.Regulatory = []Indicator{}
	}
	return st, nil
}

func canConfigure(a engine.Actor) bool {
	return a.Has(rbac.PortfolioAdmin) || a.Has(rbac.TenantAdmin)
}

// Settings restituisce le impostazioni con il permesso di modificarle.
func (s *Service) Settings(ctx context.Context, tx pgx.Tx, actor engine.Actor) (Settings, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere(rbac.ElementRead) {
		return Settings{}, engine.ErrForbidden
	}
	st, err := GetSettings(ctx, tx)
	st.CanEdit = canConfigure(actor)
	return st, err
}

// SettingsInput è la modifica delle impostazioni dei report: valgono solo i campi presenti (non nil).
type SettingsInput struct {
	Frequency    *string      `json:"frequency"`
	ReminderDays *int         `json:"reminder_days"`
	Phases       *[]string    `json:"phases"`
	Regulatory   *[]Indicator `json:"regulatory"`
}

// UpdateSettings: governo del portafoglio o amministratore del tenant.
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SettingsInput) (Settings, error) {
	if !canConfigure(actor) {
		return Settings{}, engine.ErrForbidden
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return st, err
	}
	if in.Frequency != nil {
		if _, ok := Frequencies[*in.Frequency]; !ok {
			return st, engine.InvalidValue("frequency", "periodicità non ammessa (weekly, biweekly, monthly, off)")
		}
		st.Frequency = *in.Frequency
	}
	if in.ReminderDays != nil {
		if *in.ReminderDays < 0 || *in.ReminderDays > 30 {
			return st, engine.OutOfRange("reminder_days", 0, 30, "tra 0 e 30 giorni")
		}
		st.ReminderDays = *in.ReminderDays
	}
	if in.Phases != nil {
		out, err := s.cleanPhases(ctx, tx, *in.Phases)
		if err != nil {
			return st, err
		}
		st.Phases = out
	}
	if in.Regulatory != nil {
		out, err := s.cleanRegulatory(ctx, tx, actor, *in.Regulatory)
		if err != nil {
			return st, err
		}
		st.Regulatory = out
	}
	reg, _ := json.Marshal(st.Regulatory)
	if err := reportsql.New(tx).PutReportSettings(ctx, reportsql.PutReportSettingsParams{Frequency: st.Frequency,
		ReminderDays: int32(st.ReminderDays), Phases: st.Phases, Regulatory: reg, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return st, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "report.settings.update", EntityType: "report_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		settingsAudit{Frequency: st.Frequency, ReminderDays: st.ReminderDays, Phases: len(st.Phases), Regulatory: len(st.Regulatory)}); err != nil {
		return st, err
	}
	return s.Settings(ctx, tx, actor)
}

// cleanPhases tiene solo le fasi che esistono nel processo delle richieste.
func (s *Service) cleanPhases(ctx context.Context, tx pgx.Tx, phases []string) ([]string, error) {
	t, err := engine.LoadType(ctx, tx, RequestType)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range t.States {
		known[p.Name] = true
	}
	out := []string{}
	for _, p := range phases {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !known[p] {
			return nil, engine.NotFound("phases", "", "fase «%s» inesistente nel processo delle richieste", p)
		}
		out = append(out, p)
	}
	return out, nil
}

// cleanRegulatory valida gli indicatori normativi, query compresa, nel tenant.
func (s *Service) cleanRegulatory(ctx context.Context, tx pgx.Tx, actor engine.Actor, in []Indicator) ([]Indicator, error) {
	out := []Indicator{}
	for i, r := range in {
		r.Label, r.Query = strings.TrimSpace(r.Label), strings.TrimSpace(r.Query)
		if r.Label == "" || r.Query == "" {
			return nil, engine.Required("regulatory", "indicatore %d: servono etichetta e query", i+1)
		}
		if len(r.Label) > 40 || len(r.Query) > 500 {
			return nil, engine.Required("regulatory", "indicatore %d: etichetta fino a 40 caratteri, query fino a 500", i+1)
		}
		// La query deve essere valida nel tenant (campi, valori), non solo nella sintassi.
		if _, err := s.Eng.Search(ctx, tx, actor, "tipo: "+RequestType+" "+r.Query, 1, ""); err != nil {
			var qe *engine.QueryError
			if errors.As(err, &qe) {
				return nil, engine.Required("regulatory", "indicatore «%s»: %s", r.Label, qe.Msg)
			}
			return nil, err
		}
		out = append(out, r)
	}
	if len(out) > 8 {
		return nil, engine.InvalidCode("validation.report.regulatory_too_many", "regulatory", "al massimo 8 indicatori")
	}
	return out, nil
}

// DriverValues sono le coppie (chiave, parola cercata) dei driver per i campi di query: la ricerca vale
// in italiano e in inglese.
const DriverValues = `('strategic', 'strategico'), ('strategic', 'strategic'), ('regulatory', 'normativo'), ('regulatory', 'regulatory'),
	('operational', 'operativo'), ('operational', 'operational'), ('efficiency', 'efficienza'), ('efficiency', 'efficiency'),
	('risk', 'rischio'), ('risk', 'risk')`

// RagValues sono le coppie (chiave, parola cercata) dei semafori per i campi di query.
const RagValues = `('green', 'verde'), ('green', 'green'), ('amber', 'giallo'), ('amber', 'ambra'), ('amber', 'amber'), ('red', 'rosso'), ('red', 'red')`

// DriverWord è il nome italiano del driver nella query.
var DriverWord = map[string]string{"strategic": "strategico", "regulatory": "normativo", "operational": "operativo", "efficiency": "efficienza", "risk": "rischio"}

// DriverLabel è il nome del driver come si mostra nei report.
var DriverLabel = map[string]string{"strategic": "Strategico", "regulatory": "Normativo", "operational": "Operativo", "efficiency": "Efficienza", "risk": "Riduzione del rischio"}

// Quote mette un valore tra virgolette per la query (le virgolette interne si tolgono).
func Quote(v string) string {
	return `"` + strings.ReplaceAll(v, `"`, "") + `"`
}
