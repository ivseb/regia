package flow

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/posture"
)

type (
	devboardService = devboard.Service
	postureService  = posture.Service
)

// Service compone la pagina delle pipeline.
type Service struct {
	*devboardService
	*postureService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(board *devboard.Service, post *posture.Service) *Service {
	return &Service{devboardService: board, postureService: post}
}

const (
	resultsShown = 10 // gli esiti del ramo principale in una riga
	waitingShown = 5  // le modifiche in attesa che si leggono senza aprire l'applicazione
)

// StateSilent e StateCalm completano i turni di devboard: di un'applicazione non arriva niente, o nessuno deve muoversi.
const (
	StateSilent = "silent"
	StateCalm   = "calm"
)

// Waiting è una modifica che aspetta qualcuno.
type Waiting struct {
	devboard.DevBranch
	ServiceName string `json:"service"`
	// Since: da quando aspetta.
	Since time.Time `json:"since"`
}

// Broken è un ramo principale che non passa i controlli.
type Broken struct {
	Service string `json:"service"`
	Ref     string `json:"ref"`
	Stage   string `json:"stage"`
	URL     string `json:"url"`
	// Since: il primo controllo fallito di fila. AtLeast: era già così nel più vecchio degli esiti letti.
	Since   time.Time `json:"since"`
	AtLeast bool      `json:"at_least"`
}

// Line è un'applicazione con le sue pipeline. Un servizio che non appartiene a nessuna applicazione ha una riga sua.
type Line struct {
	ID string `json:"id"`
	// Application: vuota per un servizio senza applicazione, che si riconosce da Title.
	Application *posture.Card `json:"application"`
	Title       string        `json:"title"`
	// State: per chi si ferma. broken, review, fix, calm, silent.
	State string `json:"state"`
	// Services: le parti di cui arriva qualcosa.
	Services int `json:"services"`
	// Branches: i rami aperti, compresi i fermi.
	Branches int      `json:"branches"`
	Broken   []Broken `json:"broken"`
	// Results: gli ultimi esiti del ramo principale, dal più vecchio.
	Results []devboard.Result `json:"results"`
	Review  int               `json:"review"`
	Fix     int               `json:"fix"`
	Going   int               `json:"going"`
	Stale   int               `json:"stale"`
	// Waiting: le modifiche che aspettano da più tempo, prima quelle da guardare.
	Waiting []Waiting `json:"waiting"`
	// Since: da quanto aspetta la cosa più vecchia dello stato.
	Since *time.Time `json:"since"`

	brokenResults []devboard.Result // gli esiti delle sole parti rotte
}

// Flow sono tutte le applicazioni di cui chi guarda può vedere le pipeline.
type Flow struct {
	At    time.Time `json:"at"`
	Items []Line    `json:"items"`
	// Days: dopo quanti giorni un ramo si dice fermo.
	Days int `json:"days"`
}

// PipelinesByApplication dice, applicazione per applicazione, chi deve muoversi perché le modifiche escano.
func (s *Service) PipelinesByApplication(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine bool) (*Flow, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	cards, err := s.Catalog(ctx, tx, actor, "", mine)
	if err != nil {
		return nil, err
	}
	days, err := devboard.BranchStaleDays(ctx, tx)
	if err != nil {
		return nil, err
	}
	board, _, err := s.LoadBoard(ctx, tx, actor.MemberID, devboard.MatrixFilter{})
	if err != nil {
		return nil, err
	}
	out := &Flow{At: s.devboardService.NowUTC(), Items: make([]Line, 0, len(cards)), Days: days}
	at := make(map[string]int, len(cards))
	for i := range cards {
		c := &cards[i]
		at[c.ID] = len(out.Items)
		out.Items = append(out.Items, newLine(c.ID, c.Title, c))
	}
	for _, b := range board {
		i, known := 0, false
		if b.AppID == nil && mine {
			continue
		}
		if b.AppID == nil {
			i, known = len(out.Items), true
			out.Items = append(out.Items, newLine(b.ID, b.Name, nil))
		} else {
			i, known = lookup(at, *b.AppID)
		}
		if !known { // l'applicazione è dismessa o confluita in un'altra
			continue
		}
		out.Items[i].add(b, out.At, days)
	}
	out.Items = settled(out.Items)
	return out, nil
}

func lookup(at map[string]int, id string) (int, bool) {
	i, ok := at[id]
	return i, ok
}

func newLine(id, title string, c *posture.Card) Line {
	return Line{ID: id, Title: title, Application: c, Broken: []Broken{}, Results: []devboard.Result{}, Waiting: []Waiting{}}
}

// add somma una parte dell'applicazione.
func (l *Line) add(b *devboard.BoardService, now time.Time, days int) {
	rows, _, stale := b.DevBranches(now, days)
	if len(rows)+stale == 0 {
		return
	}
	l.Services++
	l.Branches += len(rows) + stale
	l.Stale += stale
	for _, r := range rows {
		switch r.Turn {
		case devboard.TurnBroken:
			l.Broken = append(l.Broken, brokenOf(b, r))
			l.brokenResults = append(l.brokenResults, b.Results...)
		case devboard.TurnReview:
			l.Review++
		case devboard.TurnFix:
			l.Fix++
		case devboard.TurnGoing:
			l.Going++
		}
		if r.Turn == devboard.TurnReview || r.Turn == devboard.TurnFix {
			l.Waiting = append(l.Waiting, Waiting{DevBranch: r, ServiceName: b.Name, Since: waitsSince(r)})
		}
	}
	l.Results = append(l.Results, b.Results...)
}

// waitsSince: una modifica aspetta dall'ultimo esito dei suoi controlli, o dall'ultimo lavoro se è venuto dopo.
func waitsSince(r devboard.DevBranch) time.Time {
	if r.Pipeline.At != nil && r.Pipeline.At.After(r.LastAt) {
		return *r.Pipeline.At
	}
	return r.LastAt
}

func brokenOf(b *devboard.BoardService, r devboard.DevBranch) Broken {
	out := Broken{Service: b.Name, Ref: r.Ref, Stage: r.Pipeline.Stage, URL: r.Pipeline.URL, Since: waitsSince(r)}
	if since, atLeast := b.FailingSince(); since != nil {
		out.Since, out.AtLeast = *since, atLeast
	}
	return out
}

// settled completa le righe, toglie quelle senza niente da dire e le mette in ordine.
func settled(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for i := range lines {
		if lines[i].settle() {
			out = append(out, lines[i])
		}
	}
	slices.SortStableFunc(out, compareLines)
	return out
}

// settle dice per chi si ferma l'applicazione e ordina ciò che aspetta. Falso se la riga non ha niente da dire: è
// software di altri, o un servizio senza applicazione di cui non arriva nessun ramo.
func (l *Line) settle() bool {
	if len(l.Broken) > 0 { // fra gli esiti delle altre parti quello rotto si perderebbe
		l.Results = append([]devboard.Result{}, l.brokenResults...)
	}
	slices.SortFunc(l.Results, func(a, b devboard.Result) int { return a.At.Compare(b.At) })
	l.Results = l.Results[max(0, len(l.Results)-resultsShown):]
	slices.SortFunc(l.Broken, func(a, b Broken) int { return a.Since.Compare(b.Since) })
	slices.SortStableFunc(l.Waiting, func(a, b Waiting) int {
		return cmp.Or(strings.Compare(b.Turn, a.Turn), a.Since.Compare(b.Since))
	})
	switch {
	case len(l.Broken) > 0:
		l.State, l.Since = devboard.TurnBroken, &l.Broken[0].Since
	case l.Review > 0, l.Fix > 0:
		l.State, l.Since = l.Waiting[0].Turn, &l.Waiting[0].Since
	case l.Services > 0:
		l.State = StateCalm
	default:
		l.State = StateSilent
		return l.Application != nil && l.Application.InHouse
	}
	if since := l.Since; since != nil {
		at := *since // non un puntatore dentro l'elenco, che fra poco si accorcia
		l.Since = &at
	}
	l.Waiting = l.Waiting[:min(len(l.Waiting), waitingShown)]
	return true
}

var stateRank = map[string]int{devboard.TurnBroken: 0, devboard.TurnReview: 1, devboard.TurnFix: 2, StateCalm: 3, StateSilent: 4}

// compareLines mette prima chi aspetta da più tempo, dentro ogni stato.
func compareLines(a, b Line) int {
	if d := stateRank[a.State] - stateRank[b.State]; d != 0 {
		return d
	}
	if a.Since != nil && b.Since != nil {
		if d := a.Since.Compare(*b.Since); d != 0 {
			return d
		}
	}
	return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
}
