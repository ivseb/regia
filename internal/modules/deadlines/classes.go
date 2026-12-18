// Package deadlines tiene insieme ciò che deroghe ai requisiti, eccezioni sulle vulnerabilità e piani di rimedio
// hanno in comune: le classi (durata massima, rinnovi ammessi, preavviso) e la coda unica delle scadenze, con un
// registro di sorgenti a cui ogni modulo può aggiungere le sue.
package deadlines

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Tipi di richiesta a cui una classe si applica.
const (
	TipoRequisito     = "requirement"
	TipoVulnerabilita = "vulnerability"
	TipoPianoRimedio  = "remediation_plan"
)

var tipi = []string{TipoRequisito, TipoVulnerabilita, TipoPianoRimedio}

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Class è una classe di deroga: la prima (per ordinale) la cui condizione è vera per il caso si assegna alla
// richiesta e ne fissa durata massima, rinnovi ammessi e preavviso. Chi decide lo dice «Chi approva», con la
// condizione classe_deroga.
type Class struct {
	ID              string   `json:"id"`
	Key             string   `json:"key"`
	Name            string   `json:"name"`
	AppliesTo       []string `json:"applies_to"`
	Condition       string   `json:"condition"`
	MaxDays         int      `json:"max_days"`
	MaxRenewals     int      `json:"max_renewals"`
	NoticeDays      int      `json:"notice_days"`
	BodyKind        *string  `json:"body_kind"`
	RatifyInMeeting bool     `json:"ratify_in_meeting"`
	Source          string   `json:"source"`
	Ordinal         int      `json:"ordinal"`
	Archived        bool     `json:"archived"`
}

// ClassInput è il corpo di creazione e di modifica.
type ClassInput struct {
	Key             string   `json:"key"`
	Name            string   `json:"name"`
	AppliesTo       []string `json:"applies_to"`
	Condition       string   `json:"condition"`
	MaxDays         int      `json:"max_days"`
	MaxRenewals     int      `json:"max_renewals"`
	NoticeDays      *int     `json:"notice_days"`
	BodyKind        string   `json:"body_kind"`
	RatifyInMeeting bool     `json:"ratify_in_meeting"`
	Source          string   `json:"source"`
	Ordinal         *int     `json:"ordinal"`
	Archived        *bool    `json:"archived"`
}

// Case descrive la richiesta per assegnarle la classe: i fatti che la condizione può usare.
type Case struct {
	Tipo           string // requisito | vulnerabilita | piano_rimedio
	Gravita        string // critical | high | medium | low (vulnerabilità e piani)
	LivelloRischio string // chiave del livello di rischio residuo (requisiti)
	Criticita      string // criticità dell'applicazione
	Rinnovo        int    // quante volte è già stata rinnovata
}

// Facts sono i fatti della condizione di una classe.
func (c Case) Facts() engine.Facts {
	f := engine.Facts{}
	f.Set("tipo", c.Tipo)
	if c.Gravita != "" {
		f.Set("gravita", c.Gravita)
	}
	if c.LivelloRischio != "" {
		f.Set("livello_rischio", c.LivelloRischio)
	}
	if c.Criticita != "" {
		f.Set("criticita", c.Criticita)
	}
	f.Set("rinnovo", c.Rinnovo)
	return f
}

// Extra sono i dati della richiesta per «Chi approva» (approval.Facts.Extra): la classe assegnata e il resto.
func (c Case) Extra(class *Class) map[string]any {
	m := map[string]any{"tipo_deroga": c.Tipo, "rinnovo": c.Rinnovo}
	if c.Gravita != "" {
		m["gravita"] = c.Gravita
	}
	if class != nil {
		m["classe_deroga"] = class.Key
	}
	return m
}

const selectClass = `select id::text, key, name, applies_to, condition, max_days, max_renewals, notice_days, body_kind,
	ratify_in_meeting, source, ordinal, archived from waiver_classes`

func scanClass(row pgx.Row) (*Class, error) {
	c := &Class{}
	err := row.Scan(&c.ID, &c.Key, &c.Name, &c.AppliesTo, &c.Condition, &c.MaxDays, &c.MaxRenewals, &c.NoticeDays, &c.BodyKind,
		&c.RatifyInMeeting, &c.Source, &c.Ordinal, &c.Archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return c, err
}

// ListClasses elenca le classi in ordine; le archiviate solo se richiesto.
func ListClasses(ctx context.Context, tx pgx.Tx, archived bool) ([]Class, error) {
	q := selectClass
	if !archived {
		q += " where not archived"
	}
	rows, err := tx.Query(ctx, q+" order by ordinal, key")
	if err != nil {
		return nil, err
	}
	out := []Class{}
	for rows.Next() {
		c, err := scanClass(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, *c)
	}
	rows.Close()
	return out, rows.Err()
}

// ClassByID legge una classe (anche archiviata); nil se l'id è vuoto.
func ClassByID(ctx context.Context, tx pgx.Tx, id string) (*Class, error) {
	if id == "" {
		return nil, nil
	}
	return scanClass(tx.QueryRow(ctx, selectClass+" where id::text = $1", id))
}

// Assign sceglie la classe del caso: la prima, per ordinale, che vale per il tipo e la cui condizione è vera.
// Nil se nessuna classe si applica (valgono allora i massimi di sempre).
func Assign(ctx context.Context, tx pgx.Tx, c Case) (*Class, error) {
	all, err := ListClasses(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	facts := c.Facts()
	for i := range all {
		cl := &all[i]
		if !slices.Contains(cl.AppliesTo, c.Tipo) {
			continue
		}
		cond, err := engine.ParseCondition(cl.Condition)
		if err != nil {
			continue
		}
		if cond.Eval(facts) {
			return cl, nil
		}
	}
	return nil, nil
}

func canAdminister(a engine.Actor) bool {
	return a.Has(rbac.TenantAdmin) || a.Has(rbac.ProcessAdmin) || a.Has(rbac.DevsecopsAdmin)
}

func (in *ClassInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Condition = strings.TrimSpace(in.Condition)
	in.Source = strings.TrimSpace(in.Source)
	in.BodyKind = strings.TrimSpace(in.BodyKind)
	if n := len([]rune(in.Name)); n < 1 || n > 120 {
		return engine.Required("name", "il nome della classe è obbligatorio (massimo 120 caratteri)")
	}
	if len(in.AppliesTo) == 0 {
		return engine.Required("applies_to", "scegli a quali richieste vale la classe")
	}
	for _, t := range in.AppliesTo {
		if !slices.Contains(tipi, t) {
			return engine.InvalidValue("applies_to", "tipo di richiesta non ammesso: %s", t)
		}
	}
	if len(in.Condition) > 2000 {
		return engine.TooLong("condition", 2000, "la condizione è troppo lunga")
	}
	if _, err := engine.ParseCondition(in.Condition); err != nil {
		return engine.InvalidParams("validation.waivers.condition_invalid", "condition", map[string]any{"error": err.Error()}, "la condizione non è valida: %v", err)
	}
	if in.MaxDays < 1 || in.MaxDays > 1095 {
		return engine.OutOfRange("max_days", 1, 1095, "durata massima tra 1 e 1095 giorni")
	}
	if in.MaxRenewals < 0 || in.MaxRenewals > 10 {
		return engine.OutOfRange("max_renewals", 0, 10, "rinnovi ammessi tra 0 e 10")
	}
	if in.NoticeDays != nil && (*in.NoticeDays < 0 || *in.NoticeDays > 120) {
		return engine.OutOfRange("notice_days", 0, 120, "preavviso tra 0 e 120 giorni")
	}
	if in.BodyKind != "" && !keyRe.MatchString(in.BodyKind) {
		return engine.InvalidValue("body_kind", "tipo di organo non valido")
	}
	if len(in.Source) > 500 {
		return engine.TooLong("source", 500, "la fonte è troppo lunga")
	}
	return nil
}

func auditClass(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "waiver_class", EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: payload})
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// CreateClass crea una classe (chi amministra processi, vulnerabilità o l'organizzazione).
func CreateClass(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ClassInput) (*Class, error) {
	if !canAdminister(actor) {
		return nil, engine.ErrForbidden
	}
	if !keyRe.MatchString(in.Key) {
		return nil, engine.InvalidValue("key", "la chiave è fatta di minuscole, cifre e trattini bassi (massimo 40 caratteri)")
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	notice := 14
	if in.NoticeDays != nil {
		notice = *in.NoticeDays
	}
	ord := 0
	if in.Ordinal != nil {
		ord = *in.Ordinal
	} else if err := tx.QueryRow(ctx, "select coalesce(max(ordinal), 0) + 10 from waiver_classes").Scan(&ord); err != nil {
		return nil, err
	}
	var dup bool
	if err := tx.QueryRow(ctx, "select exists (select 1 from waiver_classes where key = $1)", in.Key).Scan(&dup); err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.Duplicate("key", "c'è già una classe con questa chiave")
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into waiver_classes (tenant_id, id, key, name, applies_to, condition, max_days, max_renewals, notice_days,
		body_kind, ratify_in_meeting, source, ordinal) values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, in.Key, in.Name, in.AppliesTo, in.Condition, in.MaxDays, in.MaxRenewals, notice, nullText(in.BodyKind), in.RatifyInMeeting, in.Source, ord); err != nil {
		return nil, err
	}
	if err := auditClass(ctx, tx, actor, "waiver_class.create", id, map[string]any{"key": in.Key, "max_days": in.MaxDays, "max_renewals": in.MaxRenewals}); err != nil {
		return nil, err
	}
	return ClassByID(ctx, tx, id)
}

// UpdateClass modifica una classe (la chiave non cambia). Le richieste già aperte tengono la classe che avevano:
// i nuovi massimi valgono per le prossime e per i rinnovi.
func UpdateClass(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ClassInput) (*Class, error) {
	if !canAdminister(actor) {
		return nil, engine.ErrForbidden
	}
	cur, err := ClassByID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	notice := cur.NoticeDays
	if in.NoticeDays != nil {
		notice = *in.NoticeDays
	}
	ord, archived := cur.Ordinal, cur.Archived
	if in.Ordinal != nil {
		ord = *in.Ordinal
	}
	if in.Archived != nil {
		archived = *in.Archived
	}
	if _, err := tx.Exec(ctx, `update waiver_classes set name = $2, applies_to = $3, condition = $4, max_days = $5, max_renewals = $6, notice_days = $7,
		body_kind = $8, ratify_in_meeting = $9, source = $10, ordinal = $11, archived = $12 where id::text = $1`,
		id, in.Name, in.AppliesTo, in.Condition, in.MaxDays, in.MaxRenewals, notice, nullText(in.BodyKind), in.RatifyInMeeting, in.Source, ord, archived); err != nil {
		return nil, err
	}
	if err := auditClass(ctx, tx, actor, "waiver_class.update", id, map[string]any{"key": cur.Key, "max_days": in.MaxDays, "max_renewals": in.MaxRenewals, "archived": archived}); err != nil {
		return nil, err
	}
	return ClassByID(ctx, tx, id)
}
