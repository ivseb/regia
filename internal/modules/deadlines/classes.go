package deadlines

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines/internal/deadlinessql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Tipi di richiesta a cui una classe si applica.
const (
	RequirementKind     = "requirement"
	VulnerabilityKind   = "vulnerability"
	RemediationPlanKind = "remediation_plan"
)

var tipi = []string{RequirementKind, VulnerabilityKind, RemediationPlanKind}

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Class è una classe di deroga: la prima (per ordinale) la cui condizione è vera per il caso si assegna alla
// richiesta e ne fissa durata massima, rinnovi ammessi e preavviso. Chi decide lo dice «Chi approva», con la
// condizione waiver_class.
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
	f.Set("type", c.Tipo)
	if c.Gravita != "" {
		f.Set("severity", c.Gravita)
	}
	if c.LivelloRischio != "" {
		f.Set("risk_level", c.LivelloRischio)
	}
	if c.Criticita != "" {
		f.Set("criticality", c.Criticita)
	}
	f.Set("renewal", c.Rinnovo)
	return f
}

// Extra sono i dati della richiesta per «Chi approva» (approval.Facts.Extra): la classe assegnata e il resto.
// La mappa è il contenuto libero che il nucleo di «Chi approva» si aspetta (approval.Facts.Extra).
func (c Case) Extra(class *Class) map[string]any {
	m := map[string]any{"waiver_type": c.Tipo, "renewal": c.Rinnovo}
	if c.Gravita != "" {
		m["severity"] = c.Gravita
	}
	if class != nil {
		m["waiver_class"] = class.Key
	}
	return m
}

func classOf(r deadlinessql.ClassByIDRow) Class {
	return Class{ID: r.ID, Key: r.Key, Name: r.Name, AppliesTo: r.AppliesTo, Condition: r.Condition, MaxDays: int(r.MaxDays),
		MaxRenewals: int(r.MaxRenewals), NoticeDays: int(r.NoticeDays), BodyKind: r.BodyKind, RatifyInMeeting: r.RatifyInMeeting,
		Source: r.Source, Ordinal: int(r.Ordinal), Archived: r.Archived}
}

// ListClasses elenca le classi in ordine; le archiviate solo se richiesto.
func ListClasses(ctx context.Context, tx pgx.Tx, archived bool) ([]Class, error) {
	q := deadlinessql.New(tx)
	out := []Class{}
	if archived {
		rows, err := q.ListAllClasses(ctx)
		for _, r := range rows {
			out = append(out, classOf(deadlinessql.ClassByIDRow(r)))
		}
		return out, err
	}
	rows, err := q.ListActiveClasses(ctx)
	for _, r := range rows {
		out = append(out, classOf(deadlinessql.ClassByIDRow(r)))
	}
	return out, err
}

// ClassByID legge una classe (anche archiviata); nil se l'id è vuoto.
func ClassByID(ctx context.Context, tx pgx.Tx, id string) (*Class, error) {
	if id == "" {
		return nil, nil
	}
	r, err := deadlinessql.New(tx).ClassByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c := classOf(r)
	return &c, nil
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
		// I parametri dell'errore sono liberi: li legge il catalogo di traduzione.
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

func auditClass(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "waiver_class", EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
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
	q := deadlinessql.New(tx)
	var ord int32
	if in.Ordinal == nil {
		var err error
		if ord, err = q.NextClassOrdinal(ctx); err != nil {
			return nil, err
		}
	}
	dup, err := q.ClassKeyExists(ctx, in.Key)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.Duplicate("key", "c'è già una classe con questa chiave")
	}
	if in.Ordinal != nil {
		if ord, err = sqlval.Int32(*in.Ordinal); err != nil {
			return nil, err
		}
	}
	id := db.NewID()
	if err := q.InsertClass(ctx, deadlinessql.InsertClassParams{ID: id, Key: in.Key, Name: in.Name, AppliesTo: in.AppliesTo, Condition: in.Condition,
		MaxDays: int32(in.MaxDays), MaxRenewals: int32(in.MaxRenewals), NoticeDays: int32(notice), BodyKind: sqlval.OptionalString(in.BodyKind),
		RatifyInMeeting: in.RatifyInMeeting, Source: in.Source, Ordinal: ord}); err != nil {
		return nil, err
	}
	if err := auditClass(ctx, tx, actor, "waiver_class.create", id, classCreateAudit{Key: in.Key, MaxDays: in.MaxDays, MaxRenewals: in.MaxRenewals}); err != nil {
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
	ord32, err := sqlval.Int32(ord)
	if err != nil {
		return nil, err
	}
	if err := deadlinessql.New(tx).UpdateClass(ctx, deadlinessql.UpdateClassParams{ID: id, Name: in.Name, AppliesTo: in.AppliesTo, Condition: in.Condition,
		MaxDays: int32(in.MaxDays), MaxRenewals: int32(in.MaxRenewals), NoticeDays: int32(notice), BodyKind: sqlval.OptionalString(in.BodyKind),
		RatifyInMeeting: in.RatifyInMeeting, Source: in.Source, Ordinal: ord32, Archived: archived}); err != nil {
		return nil, err
	}
	if err := auditClass(ctx, tx, actor, "waiver_class.update", id, classUpdateAudit{Key: cur.Key, MaxDays: in.MaxDays, MaxRenewals: in.MaxRenewals, Archived: archived}); err != nil {
		return nil, err
	}
	return ClassByID(ctx, tx, id)
}
