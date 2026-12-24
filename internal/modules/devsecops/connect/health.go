package connect

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/connectsql"
)

// Gli stati di un collegamento. A posto (StateAll) vuol dire che arrivano le tre cose che servono: vulnerabilità, rilasci
// e dove gira in produzione. Il resto (repository collegato, scansione settimanale, azioni nelle pipeline) è facoltativo
// e non entra nel giudizio: lo racconta «Prepara le vulnerabilità», che riprende questo stato e non ne calcola un altro.
const (
	StateStopped = "stopped"
	StatePart    = "part"
	StateNever   = "never"
	StateAll     = "all"
	// StateSupplier: software di terzi che non ha mai mandato nulla. La sua pipeline è del fornitore, quindi non è un
	// collegamento da fare.
	StateSupplier = "supplier"
)

// order è l'ordine con cui si leggono: prima ciò che si è rotto.
var order = []string{StateStopped, StatePart, StateNever, StateAll, StateSupplier}

// Le soglie del silenzio, in giorni. Sotto le due settimane si scambierebbero le ferie per un guasto.
const (
	leastSilence   = 14
	mostSilence    = 365
	unknownRhythm  = 180
	fewestDays     = 3
	rhythmLookback = 365
)

// Why è un motivo per cui un collegamento non è a posto: che cosa manca, di quale servizio, da quando.
type Why struct {
	Code    string     `json:"code"`
	Service string     `json:"service"`
	Since   *time.Time `json:"since"`
	// Every: ogni quanti giorni il dato arrivava di solito; 0 se non c'è abbastanza storia per dirlo.
	Every int `json:"every"`
}

// ServiceHealth è lo stato del collegamento di un servizio.
type ServiceHealth struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Provider   string     `json:"provider"`
	Repository string     `json:"repository"`
	State      string     `json:"state"`
	LastAt     *time.Time `json:"last_at"`
	ScanAt     *time.Time `json:"scan_at"`
	DeployAt   *time.Time `json:"deploy_at"`
	// Located: di ogni installazione in produzione si sa dove gira e da dove si raggiunge.
	Located bool  `json:"located"`
	Why     []Why `json:"why"`

	told *time.Time
	late time.Duration
}

// ApplicationHealth è lo stato del collegamento di un'applicazione: il peggiore fra quelli dei suoi servizi.
type ApplicationHealth struct {
	ID          string          `json:"id"`
	Ref         string          `json:"ref"`
	Title       string          `json:"title"`
	Criticality string          `json:"criticality"`
	Team        string          `json:"team"`
	Lead        string          `json:"lead"`
	State       string          `json:"state"`
	LastAt      *time.Time      `json:"last_at"`
	KeyUntil    *time.Time      `json:"key_until"`
	Mine        bool            `json:"mine"`
	CanConnect  bool            `json:"can_connect"`
	Services    []ServiceHealth `json:"services"`

	teamID, leadID string
}

// Reasons sono i motivi di tutti i servizi per cui l'applicazione non è a posto.
func (a *ApplicationHealth) Reasons() []Why {
	out := []Why{}
	for _, s := range a.Services {
		out = append(out, s.Why...)
	}
	return out
}

// Health è il quadro dei collegamenti.
type Health struct {
	Applications []ApplicationHealth `json:"applications"`
	// Unmapped: i servizi che mandano dati e non si sa di quale applicazione sono.
	Unmapped     int  `json:"unmapped"`
	CanConfigure bool `json:"can_configure"`
}

// silence è dopo quanti giorni senza dati un servizio ha smesso, dato in quanti giorni ha mandato qualcosa e la distanza
// abituale fra uno e l'altro.
func silence(days, gap int) int {
	if days < fewestDays {
		return unknownRhythm
	}
	return min(max(2*gap, leastSilence), mostSilence)
}

func usual(days, gap int) int {
	if days < fewestDays {
		return 0
	}
	return gap
}

func moment(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func latest(times ...*time.Time) *time.Time {
	var out *time.Time
	for _, t := range times {
		if t != nil && (out == nil || t.After(*out)) {
			out = t
		}
	}
	return out
}

func overdue(now, last time.Time, days int) time.Duration {
	return now.Sub(last) - time.Duration(days)*24*time.Hour
}

// judge dice lo stato di un servizio da ciò che è arrivato.
func judge(r connectsql.ArrivalsRow, now time.Time) ServiceHealth {
	h := ServiceHealth{ID: r.ID, Name: r.Name, Provider: r.Provider, Repository: r.Repository, State: StateAll, ScanAt: moment(r.ScanAt), DeployAt: moment(r.DeployAt),
		Located: r.Located && r.Installed, Why: []Why{}, told: moment(r.SilenceTold)}
	h.LastAt = latest(r.LastSeenAt, h.ScanAt, h.DeployAt)
	add := func(state, code string, since *time.Time, every int) {
		h.State = worst(h.State, state)
		h.Why = append(h.Why, Why{Code: code, Service: r.Name, Since: since, Every: every})
	}
	if h.LastAt == nil {
		add(StateNever, "never", nil, 0)
		return h
	}
	days, gap := int(r.AnyDays), int(r.AnyGap)
	if h.late = overdue(now, *h.LastAt, silence(days, gap)); h.late > 0 {
		add(StateStopped, "stopped", h.LastAt, usual(days, gap))
		return h
	}
	days, gap = int(r.ScanDays), int(r.ScanGap)
	switch {
	case h.ScanAt == nil:
		add(StatePart, "scans_never", nil, 0)
	case overdue(now, *h.ScanAt, silence(days, gap)) > 0:
		add(StatePart, "scans_stopped", h.ScanAt, usual(days, gap))
	}
	if h.DeployAt == nil && !r.Installed {
		add(StatePart, "deploys_never", nil, 0)
	} else if !h.Located {
		// Senza sapere dove gira e chi la raggiunge non si può dire che cosa è esposto: non è a posto.
		add(StatePart, "where_unknown", nil, 0)
	}
	return h
}

func worst(a, b string) string {
	if slices.Index(order, b) < slices.Index(order, a) {
		return b
	}
	return a
}

// overall è lo stato dell'applicazione. Un servizio mai collegato accanto a uno che manda dati è una parte che manca,
// non un'applicazione mai collegata.
func overall(origin string, services []ServiceHealth) string {
	sent := slices.ContainsFunc(services, func(s ServiceHealth) bool { return s.LastAt != nil })
	switch {
	case !sent && origin == "third_party":
		return StateSupplier
	case !sent:
		return StateNever
	}
	state := StateAll
	for _, s := range services {
		if s.State == StateNever {
			state = worst(state, StatePart)
			continue
		}
		state = worst(state, s.State)
	}
	return state
}

// load legge lo stato delle applicazioni, senza controllare chi chiede.
func load(ctx context.Context, tx pgx.Tx, now time.Time, p connectsql.ApplicationsParams) ([]ApplicationHealth, error) {
	q := connectsql.New(tx)
	rows, err := q.Applications(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]ApplicationHealth, len(rows))
	ids, at, origins := make([]string, len(rows)), make(map[string]int, len(rows)), make([]string, len(rows))
	for i, r := range rows {
		ids[i], at[r.ID], origins[i] = r.ID, i, r.Origin
		out[i] = ApplicationHealth{ID: r.ID, Ref: r.Ref, Title: r.Title, Criticality: r.Criticality, Team: r.Team, Lead: r.Lead, KeyUntil: moment(r.KeyUntil),
			Services: []ServiceHealth{}, teamID: r.TeamID, leadID: r.LeadID}
	}
	arrivals, err := q.Arrivals(ctx, connectsql.ArrivalsParams{Applications: ids, Since: pgtype.Timestamptz{Time: now.AddDate(0, 0, -rhythmLookback), Valid: true}})
	if err != nil {
		return nil, err
	}
	for _, r := range arrivals {
		a := &out[at[r.ApplicationID]]
		s := judge(r, now)
		a.Services, a.LastAt = append(a.Services, s), latest(a.LastAt, s.LastAt)
	}
	for i := range out {
		out[i].State = overall(origins[i], out[i].Services)
	}
	return out, nil
}

// Summary conta le applicazioni per stato. Applications sono quelle da collegare, quindi senza quelle dei fornitori; Silent
// quelle, fra le mai collegate, che non hanno ancora nessun servizio.
type Summary struct {
	Applications int `json:"applications"`
	Receiving    int `json:"receiving"`
	Part         int `json:"part"`
	Stopped      int `json:"stopped"`
	Never        int `json:"never"`
	Silent       int `json:"silent"`
}

func (n *Summary) add(a ApplicationHealth) {
	switch a.State {
	case StateSupplier:
		return
	case StateAll:
		n.Receiving++
	case StatePart:
		n.Part++
	case StateStopped:
		n.Stopped++
	default:
		n.Never++
		if len(a.Services) == 0 {
			n.Silent++
		}
	}
	n.Applications++
}

// NoTeam sceglie le applicazioni senza un team.
const NoTeam = "none"

// Verdicts è il giudizio sui collegamenti per chi lo mostra accanto ad altro: lo stato di ogni applicazione che actor può
// vedere, per identificativo, e quante sono in ogni stato. team vuoto vuol dire tutte.
func Verdicts(ctx context.Context, tx pgx.Tx, actor engine.Actor, now time.Time, team string) (map[string]ApplicationHealth, Summary, error) {
	apps, err := load(ctx, tx, now, connectsql.ApplicationsParams{})
	byID, sum := make(map[string]ApplicationHealth, len(apps)), Summary{}
	for _, a := range apps {
		if team != "" && a.teamID != team && (team != NoTeam || a.teamID != "") {
			continue
		}
		a.allow(actor)
		byID[a.ID] = a
		sum.add(a)
	}
	return byID, sum, err
}

// ConnectionHealth è lo stato dei collegamenti di tutte le applicazioni che chi legge può vedere, prima quelli rotti.
func (s *Service) ConnectionHealth(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Health, error) {
	if !reads(actor) {
		return nil, engine.ErrForbidden
	}
	apps, err := load(ctx, tx, s.NowUTC(), connectsql.ApplicationsParams{})
	if err != nil {
		return nil, err
	}
	for i := range apps {
		apps[i].allow(actor)
	}
	slices.SortStableFunc(apps, func(a, b ApplicationHealth) int {
		return cmp.Compare(slices.Index(order, a.State), slices.Index(order, b.State))
	})
	out := &Health{Applications: apps, CanConfigure: core.CanConfigure(actor)}
	if out.CanConfigure {
		n, err := connectsql.New(tx).Unmapped(ctx)
		if err != nil {
			return nil, err
		}
		out.Unmapped = int(n.Services)
	}
	return out, nil
}

// allow dice che cosa può fare chi legge; la scadenza della chiave la vede solo chi può rinnovarla.
func (a *ApplicationHealth) allow(actor engine.Actor) {
	a.Mine = actor.MemberID != "" && a.leadID == actor.MemberID
	a.CanConnect = connects(actor, a.leadID)
	if !a.CanConnect {
		a.KeyUntil = nil
	}
}

// StoppedApplications conta le applicazioni, fra quelle che chi legge può vedere, che hanno smesso di mandare dati.
func StoppedApplications(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	apps, err := load(ctx, tx, now, connectsql.ApplicationsParams{})
	n := 0
	for _, a := range apps {
		if a.State == StateStopped {
			n++
		}
	}
	return n, err
}
