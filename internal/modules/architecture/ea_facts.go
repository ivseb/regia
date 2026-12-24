package architecture

// Fatti dell'architettura enterprise per le condizioni di processi e regole.
//
// Applicazione: capability (nomi e codici, comprese le capability che le contengono),
// dipendenti (applicazioni che ne dipendono, a tutti i livelli), direct_dependents,
// depends_on (nomi e codici degli elementi da cui dipende direttamente), time,
// end_of_support_days (giorni alla fine supporto più vicina tra le sue tecnologie).
// Impatto: dipendenti, time e end_of_support_days della sua applicazione.
// Richiesta: max_dependents tra le applicazioni impattate.
// Esempio di regola: "dipendenti: >=5" sull'impatto apre una design review.

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
)

// dependencyNet è la rete «chi dipende da chi» tra gli elementi dell'architettura, con le applicazioni visibili.
type dependencyNet struct {
	dependents map[string][]string
	apps       map[string]bool
}

type sharedNet struct{}

// loadDependencyNet legge la rete: chi calcola i fatti di molte applicazioni di fila la legge una volta sola.
func loadDependencyNet(ctx context.Context, tx pgx.Tx) (*dependencyNet, error) {
	return engine.SharedRead(ctx, sharedNet{}, func() (*dependencyNet, error) {
		q := archsql.New(tx)
		edges, err := q.DependencyEdges(ctx)
		if err != nil {
			return nil, err
		}
		apps, err := q.VisibleApplicationIDs(ctx)
		if err != nil {
			return nil, err
		}
		n := &dependencyNet{dependents: map[string][]string{}, apps: make(map[string]bool, len(apps))}
		for _, e := range edges {
			n.dependents[e.Dependency] = append(n.dependents[e.Dependency], e.Dependent)
		}
		for _, id := range apps {
			n.apps[id] = true
		}
		return n, nil
	})
}

// count conta le applicazioni (in esercizio o no, non cancellate) che dipendono da id, a tutti i livelli e
// direttamente. Si passa anche per ciò che non è un'applicazione; un elemento già visto non si ripercorre,
// così i cicli terminano.
func (n *dependencyNet) count(id string) (all, direct int) {
	seen := map[string]bool{id: true}
	for level, first := []string{id}, true; len(level) > 0; first = false {
		var next []string
		for _, from := range level {
			for _, d := range n.dependents[from] {
				if seen[d] {
					continue
				}
				seen[d] = true
				next = append(next, d)
				if n.apps[d] {
					all++
					if first {
						direct++
					}
				}
			}
		}
		level = next
	}
	return all, direct
}

type appEA struct {
	caps       []any
	dependsOn  []any
	time       *string
	eosDays    *int
	dependents int
	direct     int
}

func loadAppEA(ctx context.Context, tx pgx.Tx, id string) (*appEA, error) {
	net, err := loadDependencyNet(ctx, tx)
	if err != nil {
		return nil, err
	}
	a := &appEA{}
	a.dependents, a.direct = net.count(id)
	q := archsql.New(tx)
	caps, err := q.SupportedCapabilities(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, c := range caps {
		a.caps = appendNameAndCode(a.caps, c.Title, c.Code)
	}
	deps, err := q.DirectDependencies(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, d := range deps {
		a.dependsOn = appendNameAndCode(a.dependsOn, d.Title, d.Code)
	}
	timing, err := q.ApplicationTimeAndSupportEnd(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	a.time = timing.TimeRating
	a.eosDays = daysLeft(dayOf(timing.SupportEnd))
	return a, nil
}

// appendNameAndCode aggiunge ai valori di un fatto il titolo e, se c'è, il codice.
func appendNameAndCode(list []any, title string, code *string) []any {
	list = append(list, title)
	if code != nil && *code != "" {
		list = append(list, *code)
	}
	return list
}

func (a *appEA) set(f engine.Facts, withLists bool) {
	f.Set("dependents", a.dependents)
	if a.time != nil {
		f.Set("time", *a.time, timeNames[*a.time])
	}
	if a.eosDays != nil {
		f.Set("end_of_support_days", *a.eosDays)
	}
	if withLists {
		f.Set("direct_dependents", a.direct)
		f.Set("capability", a.caps...)
		f.Set("depends_on", a.dependsOn...)
	}
}

func (s *Service) eaAppFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	a, err := loadAppEA(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	a.set(f, true)
	return nil
}

func (s *Service) eaImpactFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	appID, err := archsql.New(tx).ImpactApplication(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	a, err := loadAppEA(ctx, tx, appID)
	if err != nil {
		return err
	}
	a.set(f, false)
	f.Set("capability", a.caps...)
	return nil
}

func (s *Service) eaRequestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	apps, err := archsql.New(tx).ImpactedApplications(ctx, el.ID)
	if err != nil || len(apps) == 0 {
		return err
	}
	net, err := loadDependencyNet(ctx, tx)
	if err != nil {
		return err
	}
	most := 0
	for _, id := range apps {
		n, _ := net.count(id)
		most = max(most, n)
	}
	f.Set("max_dependents", most)
	return nil
}

func registerEA(s *Service, eng *engine.Service) {
	eng.Facts(AppType, s.eaAppFacts, "capability", "dependents", "direct_dependents", "depends_on", "time", "end_of_support_days")
	eng.Facts(ImpactType, s.eaImpactFacts)
	eng.Facts(RequestType, s.eaRequestFacts)
	times := []string{"tolerate", "invest", "migrate", "eliminate"}
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "capability", Name: "Capability supportate (anche quelle che le contengono)", Kind: "text"},
		engine.FactInfo{Key: "dependents", Name: "Applicazioni che ne dipendono (tutti i livelli)", Kind: "number", Example: "5"},
		engine.FactInfo{Key: "direct_dependents", Name: "Applicazioni che ne dipendono direttamente", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "depends_on", Name: "Elementi da cui dipende direttamente", Kind: "text"},
		engine.FactInfo{Key: "time", Name: "Valutazione TIME", Kind: "text", Values: times, ValueNames: timeNames},
		engine.FactInfo{Key: "end_of_support_days", Name: "Giorni alla fine supporto delle tecnologie", Kind: "number", Example: "90"},
	)
	eng.DescribeFacts(ImpactType,
		engine.FactInfo{Key: "dependents", Name: "Applicazioni che dipendono dall'applicazione impattata", Kind: "number", Example: "5"},
		engine.FactInfo{Key: "capability", Name: "Capability dell'applicazione impattata", Kind: "text"},
		engine.FactInfo{Key: "time", Name: "Valutazione TIME dell'applicazione", Kind: "text", Values: times, ValueNames: timeNames},
		engine.FactInfo{Key: "end_of_support_days", Name: "Giorni alla fine supporto dell'applicazione", Kind: "number", Example: "90"},
	)
	eng.DescribeFacts(RequestType,
		engine.FactInfo{Key: "max_dependents", Name: "Massimo di applicazioni dipendenti tra quelle impattate", Kind: "number", Example: "5"},
	)
	raw, err := starters.ReadFile("starter/capability_standard.json")
	if err != nil {
		panic(err)
	}
	eng.Starter(raw)
}
