package reviews

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Summary è una valutazione negli elenchi (dettaglio della richiesta, inbox).
type Summary struct {
	DisputeOpen     bool       `json:"dispute_open,omitempty"`
	ID              string     `json:"id"`
	Key             string     `json:"key"`
	Title           string     `json:"title"`
	TypeKey         string     `json:"type_key"`
	TypeName        string     `json:"type_name"`
	Scope           string     `json:"scope"`
	Mandatory       bool       `json:"mandatory"`
	Unassigned      bool       `json:"unassigned"` // Team è una competenza senza un'unità che la esamini
	Team            string     `json:"team"`
	Stage           string     `json:"stage"`
	State           string     `json:"state"`
	StateCategory   string     `json:"state_category"`
	RequestKey      string     `json:"request_key"`
	RequestTitle    string     `json:"request_title"`
	ImpactKey       *string    `json:"impact_key"`
	Application     *string    `json:"application"`
	DueOn           *time.Time `json:"-"`
	Due             *string    `json:"due_on"`
	Paused          bool       `json:"paused"`
	LateDays        int        `json:"late_days"`
	OutcomeLabel    *string    `json:"outcome_label"`
	OutcomePolarity *string    `json:"outcome_polarity"`
	RequiredTotal   int        `json:"required_total"`
	RequiredMissing int        `json:"required_missing"`
	Superseded      bool       `json:"superseded"`
	CreatedAt       time.Time  `json:"created_at"`
	Role            string     `json:"role,omitempty"` // inbox: compile | team
	// OnProject: la valutazione è di un progetto (request_* sono il progetto, impact_key il work package).
	OnProject bool `json:"on_project"`
}

// summariesOf traduce le righe degli elenchi e calcola i giorni di ritardo.
func (s *Service) summariesOf(rows []reviewsql.SummariesOfSubjectRow, cal *calendar.Calendar) []Summary {
	today := s.today()
	// I giorni di ritardo si contano giorno per giorno: pochi valori diversi per molte righe.
	late := map[time.Time]int{}
	return convertRows(rows, func(r reviewsql.SummariesOfSubjectRow) Summary {
		x := Summary{ID: r.ID, Key: sqlval.Deref(r.Key), Title: r.Title, TypeKey: r.TypeKey, TypeName: r.TypeName, Scope: r.Scope,
			Mandatory: r.Mandatory, Team: sqlval.Deref(r.Team), Unassigned: isTrue(r.Unassigned), Stage: r.Stage, State: sqlval.Deref(r.State), StateCategory: sqlval.Deref(r.StateCategory),
			RequestKey: sqlval.Deref(r.RequestKey), RequestTitle: r.RequestTitle, ImpactKey: r.ImpactKey, Application: r.Application,
			Paused: isTrue(r.Paused) && !(compiling(r.Stage) && r.CompileDueOn != nil), OutcomeLabel: r.OutcomeLabel, OutcomePolarity: r.OutcomePolarity,
			RequiredTotal: int(r.RequiredTotal), RequiredMissing: int(r.RequiredMissing), Superseded: isTrue(r.Superseded),
			CreatedAt: r.CreatedAt, OnProject: isTrue(r.OnProject), DisputeOpen: isTrue(r.DisputeOpen)}
		var running bool
		if x.DueOn, running = currentDue(r.Stage, r.DueOn, r.CompileDueOn); x.DueOn != nil {
			d := x.DueOn.Format(time.DateOnly)
			x.Due = &d
			if running {
				n, ok := late[*x.DueOn]
				if !ok {
					n = cal.Late(*x.DueOn, today)
					late[*x.DueOn] = n
				}
				x.LateDays = n
			}
		}
		return x
	})
}

// TypeOption è un tipo che l'attore può aprire a mano.
type TypeOption struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Team      string `json:"team"`
	Mandatory bool   `json:"mandatory"`
}

// ImpactOption è un impatto della richiesta (per aprire una valutazione per applicazione).
type ImpactOption struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Application string `json:"application"`
}

// ElementReviews è la sezione "Valutazioni" del dettaglio di una richiesta o di un impatto.
type ElementReviews struct {
	Items   []Summary      `json:"items"`
	Types   []TypeOption   `json:"types"`   // tipi apribili a mano dall'attore
	Impacts []ImpactOption `json:"impacts"` // per i tipi con ambito impatto (solo sulla richiesta)
	// Facts: i fatti che le condizioni dei gate leggono; i nomi li decide il nucleo, non c'è un elenco fisso.
	Facts map[string]any `json:"facts"` // conteggi per i gate
}

// ForElement elenca le valutazioni di una richiesta (comprese quelle dei suoi impatti) o
// di un impatto, con i tipi che l'attore può aprire.
func (s *Service) ForElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ElementReviews, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &ElementReviews{Items: []Summary{}, Types: []TypeOption{}, Impacts: []ImpactOption{}, Facts: map[string]any{}}
	var req *engine.Element
	switch el.TypeKey {
	case RequestType, ProjectType:
		req = el
	case ImpactType, WorkPackageType:
		if req, err = s.eng.Get(ctx, tx, reader(actor.MemberID), sqlval.Deref(el.ParentID)); err != nil {
			return nil, err
		}
	default:
		return nil, engine.ErrNotFound
	}
	cal := orgCal(ctx, tx)
	rows, err := reviewsql.New(tx).SummariesOfSubject(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	out.Items = s.summariesOf(rows, cal)
	f := engine.Facts{}
	count := func() error { return s.counts(ctx, tx, el.ID, f) }
	if el.TypeKey == ProjectType {
		// Anche le due parti per i cancelli: il progetto nell'insieme e i work package.
		count = func() error { return s.projectFacts(ctx, tx, el, f) }
	}
	if err := count(); err != nil {
		return nil, err
	}
	addFacts(out.Facts, f)
	if req.StateCategory == "done" || req.StateCategory == "cancelled" {
		return out, nil
	}
	if out.Types, err = s.openableTypes(ctx, tx, actor, el, req); err != nil {
		return nil, err
	}
	if el.TypeKey == RequestType {
		impacts, err := reviewsql.New(tx).ImpactOptions(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		out.Impacts = convertRows(impacts, func(r reviewsql.ImpactOptionsRow) ImpactOption { return ImpactOption(r) })
	}
	if el.TypeKey == ProjectType {
		// Per i tipi con ambito work package: i work package aperti, con l'applicazione se c'è.
		workPackages, err := reviewsql.New(tx).WorkPackageOptions(ctx, el.ID)
		if err != nil {
			return nil, err
		}
		out.Impacts = convertRows(workPackages, func(r reviewsql.WorkPackageOptionsRow) ImpactOption { return ImpactOption(r) })
	}
	return out, nil
}

// openableTypes elenca i tipi che chi guarda può aprire a mano su questo elemento: con permesso generale sulla richiesta o come membro del team del tipo.
func (s *Service) openableTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor, el, req *engine.Element) ([]TypeOption, error) {
	out := []TypeOption{}
	types, err := s.Types(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	general, err := s.canOpen(ctx, tx, actor, req, nil)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		if t.Archived || t.TemplateIDCu == nil || !slices.Contains(scopesOn(el.TypeKey), t.Scope) ||
			(el.TypeKey == ImpactType && t.Scope == ScopeRequest) {
			continue
		}
		ok := general
		if !ok {
			if ok, err = inUnit(ctx, tx, t.UnitID, actor.MemberID); err != nil {
				return nil, err
			}
		}
		if ok {
			out = append(out, TypeOption{Key: t.Key, Name: t.Name, Scope: t.Scope, Team: t.Unit, Mandatory: t.Mandatory})
		}
	}
	return out, nil
}

// addFacts porta i fatti dei gate nella forma della risposta: un valore solo resta scalare.
func addFacts(out map[string]any, f engine.Facts) {
	for k, v := range f {
		if len(v) == 1 {
			out[k] = v[0]
		} else {
			out[k] = v
		}
	}
}

// Inbox sono le valutazioni che riguardano l'attore: da compilare (chi avvia il
// questionario o ha una sezione assegnata) e da esaminare (il suo team), per scadenza.
type Inbox struct {
	Compile []Summary `json:"compile"`
	Team    []Summary `json:"team"`
	// Revisit: valutazioni concluse del suo team che usavano un dato del dossier poi cambiato.
	Revisit []Summary `json:"revisit"`
	// Dispute: valutazioni con un disaccordo sull'esito che aspetta la sua decisione (disagreement.go).
	Dispute []Summary `json:"dispute"`
	// More: la coda ha altre voci oltre le prime InboxLimit (le più urgenti).
	More bool `json:"more"`
}

// InboxLimit: voci per coda se il client non chiede altro. Con 1.200 valutazioni in coda la
// risposta pesava 800 KB e 110 ms (benchmark 2026-11-24): si mostrano le più urgenti e
// l'interfaccia chiede il resto (limit) quando More è vero. InboxMax è il tetto della richiesta.
const (
	InboxLimit = 300
	InboxMax   = 5000
)

// Inbox dà le code di lavoro dell'attore, ognuna con al più InboxLimit valutazioni, le più urgenti per prime;
// More dice se ce ne sono altre. Senza un membro associato all'attore restituisce code vuote.
func (s *Service) Inbox(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Inbox, error) {
	return s.InboxN(ctx, tx, actor, InboxLimit)
}

// InboxN è Inbox con il numero di voci per coda (0 = InboxLimit).
func (s *Service) InboxN(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) (*Inbox, error) {
	out := &Inbox{Compile: []Summary{}, Team: []Summary{}, Revisit: []Summary{}, Dispute: []Summary{}}
	if actor.MemberID == "" {
		return out, nil
	}
	if limit <= 0 {
		limit = InboxLimit
	}
	limit = min(limit, InboxMax)
	q := reviewsql.New(tx)
	// Ogni coda chiede una voce in più del limite: se arriva, ce ne sono altre (More).
	max := int32(limit) + 1
	var err error
	var more bool
	// Da compilare: questionari avviati o con una sezione assegnata (l'indice delle code è nella migrazione 0043).
	out.Compile, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
		return q.InboxCompileIDs(ctx, reviewsql.InboxCompileIDsParams{MemberID: actor.MemberID, MaxRows: max})
	})
	if err != nil {
		return nil, err
	}
	out.More = more
	// Da esaminare: i team di cui l'attore è responsabile o membro del gruppo. Senza team niente query.
	teams, err := q.TeamsOfMember(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	if len(teams) > 0 {
		out.Team, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
			return q.InboxTeamIDs(ctx, reviewsql.InboxTeamIDsParams{Teams: teams, MaxRows: max})
		})
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
		out.Revisit, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
			return q.InboxRevisitIDs(ctx, reviewsql.InboxRevisitIDsParams{Teams: teams, MaxRows: max})
		})
		if err != nil {
			return nil, err
		}
		out.More = out.More || more
	}
	// Disaccordi da decidere: quelli dei team di cui l'attore è responsabile, se non ha deciso lui l'esito; a chi
	// amministra l'organizzazione quelli senza un livello sopra (l'esito l'ha dato il responsabile, o il team non ne ha uno).
	out.Dispute, more, err = s.inboxQueue(ctx, tx, limit, func() ([]string, error) {
		return q.InboxDisputeIDs(ctx, reviewsql.InboxDisputeIDsParams{MemberID: actor.MemberID, IsAdmin: engine.ActsAsAdmin(actor), MaxRows: max})
	})
	if err != nil {
		return nil, err
	}
	out.More = out.More || more
	tagRole(out.Dispute, "dispute")
	tagRole(out.Revisit, "revisit")
	tagRole(out.Compile, "compile")
	tagRole(out.Team, "team")
	return out, nil
}

func tagRole(items []Summary, role string) {
	for i := range items {
		items[i].Role = role
	}
}

// inboxQueue legge una coda: prima gli id delle più urgenti (solo ext_review, ordinata come
// l'indice delle code), poi il dettaglio con i join per quelle sole. Per scadenza, poi per
// creazione (gli id degli elementi sono ordinati nel tempo).
func (s *Service) inboxQueue(ctx context.Context, tx pgx.Tx, limit int, ids func() ([]string, error)) ([]Summary, bool, error) {
	list, err := ids()
	if err != nil || len(list) == 0 {
		return []Summary{}, false, err
	}
	more := len(list) > limit
	if more {
		list = list[:limit]
	}
	rows, err := reviewsql.New(tx).SummariesByIDs(ctx, list)
	if err != nil {
		return nil, false, err
	}
	return s.summariesOf(convertRows(rows, func(r reviewsql.SummariesByIDsRow) reviewsql.SummariesOfSubjectRow {
		return reviewsql.SummariesOfSubjectRow(r)
	}), orgCal(ctx, tx)), more, nil
}
