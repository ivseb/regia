package plan

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/platform/sqlval"
)

// Finestra e classe del change. Il change è un elemento con processo (changes.element_id) e
// porta i campi classe_change, finestra_inizio, finestra_fine e modello_standard. Il gate li legge dai
// valori dell'elemento, senza dipendere dal modulo che li definisce: se un campo manca, o ha un formato
// diverso dall'atteso, vale come non compilato.

// Chiavi dei campi del change.
const (
	FieldChangeClass    = "classe_change"
	FieldChangeStart    = "finestra_inizio"
	FieldChangeEnd      = "finestra_fine"
	FieldChangeModel    = "modello_standard"
	ChangeClassStandard = "standard"
	ChangeClassNormal   = "normal"
	ChangeClassEmerg    = "emergency"
)

// WindowSpec è una finestra ricorrente, come la regola «finestra di rilascio»: giorni (1 = lunedì … 7),
// orari HH:MM e fuso. Il modello standard può portarne una sua.
type WindowSpec struct {
	Days     []int  `json:"days"`
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
}

// ModelWindow è l'aggancio con cui il tipo «modello di change standard» dice la finestra di un modello,
// dalla sua chiave (campo modello_standard del change). nil o risultato nil: il modello non ha finestra.
var ModelWindow func(ctx context.Context, tx pgx.Tx, model string) (*WindowSpec, error)

// SetModelWindow imposta l'aggancio e restituisce quello di prima: una prova lo rimette a posto.
func SetModelWindow(f func(ctx context.Context, tx pgx.Tx, model string) (*WindowSpec, error)) func(ctx context.Context, tx pgx.Tx, model string) (*WindowSpec, error) {
	prev := ModelWindow
	ModelWindow = f
	return prev
}

// ChangeSchedule sono i dati di pianificazione di un change, letti dal suo elemento.
type ChangeSchedule struct {
	Class string     // standard, normal, emergency; vuoto se non indicata
	Start *time.Time // inizio della finestra autorizzata
	End   *time.Time // fine della finestra autorizzata
	Model string     // chiave del modello standard
}

// HasWindow dice se il change ha una finestra completa e sensata.
func (c *ChangeSchedule) HasWindow() bool {
	return c != nil && c.Start != nil && c.End != nil && c.End.After(*c.Start)
}

// ChangeScheduleOf legge classe, finestra e modello dall'elemento del change.
func ChangeScheduleOf(ctx context.Context, tx pgx.Tx, elementID string) (*ChangeSchedule, error) {
	row, err := plansql.New(tx).ChangeScheduleFields(ctx, plansql.ChangeScheduleFieldsParams{ClassKey: FieldChangeClass,
		StartKey: FieldChangeStart, EndKey: FieldChangeEnd, ModelKey: FieldChangeModel, ElementID: elementID})
	if errors.Is(err, pgx.ErrNoRows) {
		return &ChangeSchedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &ChangeSchedule{Class: ClassOf(row.ClassName), Start: ParseFlexTime(row.WindowStart, false), End: ParseFlexTime(row.WindowEnd, true),
		Model: strings.TrimSpace(row.Model)}, nil
}

// ClassOf riconduce il nome della classe a una delle tre note (anche in inglese); il resto è «».
func ClassOf(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasPrefix(n, "emerg"):
		return ChangeClassEmerg
	case strings.HasPrefix(n, "stand"):
		return ChangeClassStandard
	case strings.HasPrefix(n, "norm"):
		return ChangeClassNormal
	}
	return ""
}

// ParseFlexTime legge un istante in modo tollerante: RFC 3339 (il formato dei campi data-ora), senza
// fuso («2026-12-10T20:00», UTC) o una sola data (inizio o fine della giornata). Illeggibile: nil.
func ParseFlexTime(s string, endOfDay bool) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Minute)
		}
		return &t
	}
	return nil
}

// ChangeInfo è il change del gate con autorizzazione e pianificazione.
type ChangeInfo struct {
	Auth  *ChangeAuth
	Sched *ChangeSchedule
}

// Authorized dice se il change è autorizzato; su un change assente vale falso.
func (c *ChangeInfo) Authorized() bool { return c != nil && c.Auth.Authorized() }

// Emergency dice se il change è autorizzato ed è di classe emergenza.
func (c *ChangeInfo) Emergency() bool {
	return c.Authorized() && c.Sched != nil && c.Sched.Class == ChangeClassEmerg
}

// LoadChangeInfo carica autorizzazione e pianificazione del change dal suo numero. Se il
// change non esiste restituisce nil senza errore.
func LoadChangeInfo(ctx context.Context, tx pgx.Tx, number string) (*ChangeInfo, error) {
	ca, err := ChangeAuthorization(ctx, tx, number)
	if err != nil || ca == nil {
		return nil, err
	}
	ci := &ChangeInfo{Auth: ca, Sched: &ChangeSchedule{}}
	if ca.ElementID != nil {
		if ci.Sched, err = ChangeScheduleOf(ctx, tx, *ca.ElementID); err != nil {
			return nil, err
		}
	}
	return ci, nil
}

// ---------------------------------------------------------------------------
// Blocchi dei rilasci condivisi

// Blackout è un blocco dei rilasci dell'organizzazione, valido per gli ambienti indicati (o per tutti).
type Blackout struct {
	ID           string    `json:"id"`
	From         string    `json:"from"` // AAAA-MM-GG
	To           string    `json:"to"`
	Label        string    `json:"label"`
	Environments []string  `json:"environments"`
	CreatedAt    time.Time `json:"created_at"`
}

// BlackoutInput è un blocco da creare o modificare.
type BlackoutInput struct {
	From         string   `json:"from"`
	To           string   `json:"to"`
	Label        string   `json:"label"`
	Environments []string `json:"environments"`
}

// ListBlackouts elenca i blocchi condivisi che toccano l'intervallo (date AAAA-MM-GG; vuote = senza limite).
func ListBlackouts(ctx context.Context, tx pgx.Tx, from, to string) ([]Blackout, error) {
	rows, err := plansql.New(tx).ListBlackouts(ctx, plansql.ListBlackoutsParams{FromDay: from, ToDay: to})
	if err != nil {
		return nil, err
	}
	out := make([]Blackout, 0, len(rows))
	for _, r := range rows {
		out = append(out, blackoutOf(plansql.InsertBlackoutRow(r)))
	}
	return out, nil
}

func blackoutOf(r plansql.InsertBlackoutRow) Blackout {
	b := Blackout{ID: r.ID, From: r.DateFrom, To: r.DateTo, Label: r.Label, Environments: r.Environments, CreatedAt: r.CreatedAt}
	if b.Environments == nil {
		b.Environments = []string{}
	}
	return b
}

func cleanBlackout(in BlackoutInput) (BlackoutInput, error) {
	f, e1 := time.Parse(time.DateOnly, strings.TrimSpace(in.From))
	t, e2 := time.Parse(time.DateOnly, strings.TrimSpace(in.To))
	if e1 != nil || e2 != nil || t.Before(f) {
		return in, engine.InvalidCode("validation.devsecops.blackout_dates", "from", "un blocco ha date non valide (AAAA-MM-GG, dal non dopo al)")
	}
	in.From, in.To, in.Label = f.Format(time.DateOnly), t.Format(time.DateOnly), core.Clip(strings.TrimSpace(in.Label), 120)
	envs := []string{}
	for _, e := range in.Environments {
		if e = core.NormEnv(strings.TrimSpace(e)); e != "" && !slices.Contains(envs, e) {
			envs = append(envs, e)
		}
	}
	if len(envs) > 20 {
		return in, engine.InvalidCode("validation.devsecops.blackout_envs", "environments", "al massimo 20 ambienti per blocco")
	}
	in.Environments = envs
	return in, nil
}

// SaveBlackout crea (id vuoto) o modifica un blocco condiviso. Lo configura chi configura il gate.
func SaveBlackout(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in BlackoutInput) (*Blackout, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	in, err := cleanBlackout(in)
	if err != nil {
		return nil, err
	}
	q := plansql.New(tx)
	var row plansql.InsertBlackoutRow
	if id == "" {
		row, err = q.InsertBlackout(ctx, plansql.InsertBlackoutParams{FromDay: in.From, ToDay: in.To, Label: in.Label,
			Environments: in.Environments, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var upd plansql.UpdateBlackoutRow
		upd, err = q.UpdateBlackout(ctx, plansql.UpdateBlackoutParams{ID: id, FromDay: in.From, ToDay: in.To, Label: in.Label, Environments: in.Environments})
		row = plansql.InsertBlackoutRow(upd)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out := blackoutOf(row)
	action := "devsecops.blackout.created"
	if id != "" {
		action = "devsecops.blackout.updated"
	}
	if err := PlanOpsAudit(ctx, tx, actor, action, "change_blackout", out.ID, BlackoutPayload(in)); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteBlackout toglie un blocco condiviso.
func DeleteBlackout(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !core.CanConfigure(actor) {
		return engine.ErrForbidden
	}
	gone, err := plansql.New(tx).DeleteBlackout(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return PlanOpsAudit(ctx, tx, actor, "devsecops.blackout.deleted", "change_blackout", id,
		BlackoutPayload{From: gone.DateFrom, To: gone.DateTo, Label: gone.Label, Environments: gone.Environments})
}

// SharedBlackouts sono i blocchi condivisi che coprono il giorno (AAAA-MM-GG) per l'ambiente, come blocchi della regola.
func SharedBlackouts(ctx context.Context, tx pgx.Tx, env, day string) ([]BlackoutPeriod, error) {
	rows, err := plansql.New(tx).SharedBlackouts(ctx, plansql.SharedBlackoutsParams{Day: day, Env: env})
	if err != nil {
		return nil, err
	}
	out := make([]BlackoutPeriod, 0, len(rows))
	for _, r := range rows {
		out = append(out, BlackoutPeriod{From: r.DateFrom, To: r.DateTo, Label: r.Label})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Condizioni del CAB ancora aperte

// OpenCABConditions sono le condizioni aperte dell'ultima approvazione andata a buon fine dell'elemento del change.
func OpenCABConditions(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	rows, err := plansql.New(tx).OpenCABConditions(ctx, &elementID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		text := strings.TrimSpace(r.Text)
		switch {
		case r.Owner != "" && r.Due != "":
			text += " (responsabile " + r.Owner + ", entro " + r.Due + ")"
		case r.Owner != "":
			text += " (responsabile " + r.Owner + ")"
		case r.Due != "":
			text += " (entro " + r.Due + ")"
		}
		out = append(out, text)
	}
	return out, nil
}

// WindowSpanText scrive la finestra del change nel suo fuso: «gio 10/12, 20:00–23:00» o «dal gio 10/12 20:00 al ven 11/12 02:00».
func WindowSpanText(start, end time.Time) string {
	d := func(t time.Time) string {
		wd := int(t.Weekday())
		if wd == 0 {
			wd = 7
		}
		return DayNames[wd] + " " + t.Format("02/01")
	}
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return d(start) + ", " + start.Format("15:04") + "–" + end.Format("15:04")
	}
	return "dal " + d(start) + " " + start.Format("15:04") + " al " + d(end) + " " + end.Format("15:04")
}

// RequestByRef risolve la chiave di una richiesta nel suo id; stringa vuota (senza errore)
// se la richiesta non esiste.
func RequestByRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	id, err := gatesql.New(tx).RequestByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// DayNames sono i giorni abbreviati indicizzati come il giorno ISO (1 = lunedì, 7 = domenica);
// la posizione 0 è vuota.
var DayNames = []string{"", "lun", "mar", "mer", "gio", "ven", "sab", "dom"}

// BlackoutPeriod è un blocco condiviso nel formato con cui entra nella valutazione della
// finestra del change: periodo (AAAA-MM-GG) ed etichetta facoltativa.
type BlackoutPeriod struct {
	From  string `json:"from"` // AAAA-MM-GG
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}
