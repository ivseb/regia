package devsecops

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Finestra e classe del change (ondata 3). Il change è un elemento con processo (changes.element_id) e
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
	ChangeClassNormal   = "normale"
	ChangeClassEmerg    = "emergenza"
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

// ChangeSchedule sono i dati di pianificazione di un change, letti dal suo elemento.
type ChangeSchedule struct {
	Class string     // standard, normale, emergenza; vuoto se non indicata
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
	var class, start, end, model string
	err := tx.QueryRow(ctx, `select coalesce(o.name, e.fields->>'`+FieldChangeClass+`', ''),
			coalesce(e.fields->>'`+FieldChangeStart+`', ''), coalesce(e.fields->>'`+FieldChangeEnd+`', ''),
			coalesce(e.fields->>'`+FieldChangeModel+`', '')
		from elements e left join options o on o.tenant_id = e.tenant_id and o.id::text = e.fields->>'`+FieldChangeClass+`'
		where e.id = $1`, elementID).Scan(&class, &start, &end, &model)
	if errors.Is(err, pgx.ErrNoRows) {
		return &ChangeSchedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &ChangeSchedule{Class: classOf(class), Start: parseFlexTime(start, false), End: parseFlexTime(end, true), Model: strings.TrimSpace(model)}, nil
}

// classOf riconduce il nome della classe a una delle tre note (anche in inglese); il resto è «».
func classOf(name string) string {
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

// parseFlexTime legge un istante in modo tollerante: RFC 3339 (il formato dei campi data-ora), senza
// fuso («2026-12-10T20:00», UTC) o una sola data (inizio o fine della giornata). Illeggibile: nil.
func parseFlexTime(s string, endOfDay bool) *time.Time {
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

// changeInfo è il change del gate con autorizzazione e pianificazione.
type changeInfo struct {
	Auth  *ChangeAuth
	Sched *ChangeSchedule
}

func (c *changeInfo) authorized() bool { return c != nil && c.Auth.Authorized() }

func (c *changeInfo) emergency() bool {
	return c.authorized() && c.Sched != nil && c.Sched.Class == ChangeClassEmerg
}

func loadChangeInfo(ctx context.Context, tx pgx.Tx, number string) (*changeInfo, error) {
	ca, err := ChangeAuthorization(ctx, tx, number)
	if err != nil || ca == nil {
		return nil, err
	}
	ci := &changeInfo{Auth: ca, Sched: &ChangeSchedule{}}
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

const blackoutCols = `id::text, to_char(date_from, 'YYYY-MM-DD'), to_char(date_to, 'YYYY-MM-DD'), label, environments, created_at`

// ListBlackouts elenca i blocchi condivisi che toccano l'intervallo (date AAAA-MM-GG; vuote = senza limite).
func ListBlackouts(ctx context.Context, tx pgx.Tx, from, to string) ([]Blackout, error) {
	rows, err := tx.Query(ctx, `select `+blackoutCols+` from change_blackouts
		where ($1 = '' or date_to >= nullif($1, '')::date) and ($2 = '' or date_from <= nullif($2, '')::date)
		order by date_from, date_to, created_at`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanBlackout)
}

func scanBlackout(row pgx.CollectableRow) (Blackout, error) {
	var b Blackout
	err := row.Scan(&b.ID, &b.From, &b.To, &b.Label, &b.Environments, &b.CreatedAt)
	if b.Environments == nil {
		b.Environments = []string{}
	}
	return b, err
}

func cleanBlackout(in BlackoutInput) (BlackoutInput, error) {
	f, e1 := time.Parse(time.DateOnly, strings.TrimSpace(in.From))
	t, e2 := time.Parse(time.DateOnly, strings.TrimSpace(in.To))
	if e1 != nil || e2 != nil || t.Before(f) {
		return in, engine.InvalidCode("validation.devsecops.blackout_dates", "from", "un blocco ha date non valide (AAAA-MM-GG, dal non dopo al)")
	}
	in.From, in.To, in.Label = f.Format(time.DateOnly), t.Format(time.DateOnly), clip(strings.TrimSpace(in.Label), 120)
	envs := []string{}
	for _, e := range in.Environments {
		if e = normEnv(strings.TrimSpace(e)); e != "" && !slices.Contains(envs, e) {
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
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	in, err := cleanBlackout(in)
	if err != nil {
		return nil, err
	}
	var by *string
	if actor.MemberID != "" {
		by = &actor.MemberID
	}
	var row pgx.Rows
	if id == "" {
		row, err = tx.Query(ctx, `insert into change_blackouts (tenant_id, date_from, date_to, label, environments, created_by)
			values (app_tenant(), $1, $2, $3, $4, $5) returning `+blackoutCols, in.From, in.To, in.Label, in.Environments, by)
	} else {
		row, err = tx.Query(ctx, `update change_blackouts set date_from = $2, date_to = $3, label = $4, environments = $5
			where id = $1 returning `+blackoutCols, id, in.From, in.To, in.Label, in.Environments)
	}
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(row, scanBlackout)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, engine.ErrNotFound
	}
	action := "devsecops.blackout.created"
	if id != "" {
		action = "devsecops.blackout.updated"
	}
	if err := auditEvent(ctx, tx, actor, action, "change_blackout", out[0].ID, map[string]any{"from": in.From, "to": in.To, "label": in.Label, "environments": in.Environments}); err != nil {
		return nil, err
	}
	return &out[0], nil
}

// DeleteBlackout toglie un blocco condiviso.
func DeleteBlackout(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !CanConfigure(actor) {
		return engine.ErrForbidden
	}
	var label string
	err := tx.QueryRow(ctx, `delete from change_blackouts where id = $1 returning label`, id).Scan(&label)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	return auditEvent(ctx, tx, actor, "devsecops.blackout.deleted", "change_blackout", id, map[string]any{"label": label})
}

// sharedBlackouts sono i blocchi condivisi che coprono il giorno (AAAA-MM-GG) per l'ambiente, come blocchi della regola.
func sharedBlackouts(ctx context.Context, tx pgx.Tx, env, day string) ([]blackout, error) {
	rows, err := tx.Query(ctx, `select to_char(date_from, 'YYYY-MM-DD'), to_char(date_to, 'YYYY-MM-DD'), label from change_blackouts
		where date_from <= $1::date and date_to >= $1::date and (cardinality(environments) = 0 or $2 = any(environments))
		order by date_from`, day, env)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (blackout, error) {
		var b blackout
		err := r.Scan(&b.From, &b.To, &b.Label)
		return b, err
	})
}

// ---------------------------------------------------------------------------
// Condizioni del CAB ancora aperte

// openCABConditions sono le condizioni aperte dell'ultima approvazione andata a buon fine dell'elemento del change.
func openCABConditions(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select c.text, coalesce(m.display_name, ''), coalesce(to_char(c.due_date, 'DD/MM/YYYY'), '')
		from approval_conditions c left join members m on m.tenant_id = c.tenant_id and m.id = c.owner_id
		where c.status = 'open' and c.request_id = (select r.id from approval_requests r where r.element_id = $1
			and r.status in ('approved', 'approved_with_conditions') order by r.closed_at desc nulls last, r.requested_at desc limit 1)
		order by c.ordinal`, elementID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
		var text, owner, due string
		if err := r.Scan(&text, &owner, &due); err != nil {
			return "", err
		}
		text = strings.TrimSpace(text)
		switch {
		case owner != "" && due != "":
			return text + " (responsabile " + owner + ", entro " + due + ")", nil
		case owner != "":
			return text + " (responsabile " + owner + ")", nil
		case due != "":
			return text + " (entro " + due + ")", nil
		}
		return text, nil
	})
}

// windowSpanText scrive la finestra del change nel suo fuso: «gio 10/12, 20:00–23:00» o «dal gio 10/12 20:00 al ven 11/12 02:00».
func windowSpanText(start, end time.Time) string {
	d := func(t time.Time) string {
		wd := int(t.Weekday())
		if wd == 0 {
			wd = 7
		}
		return dayNames[wd] + " " + t.Format("02/01")
	}
	if start.Format(time.DateOnly) == end.Format(time.DateOnly) {
		return d(start) + ", " + start.Format("15:04") + "–" + end.Format("15:04")
	}
	return "dal " + d(start) + " " + start.Format("15:04") + " al " + d(end) + " " + end.Format("15:04")
}
