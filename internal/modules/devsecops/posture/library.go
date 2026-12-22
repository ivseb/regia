package posture

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/posturesql"
)

// LibraryUse è un punto in cui si usa una libreria.
type LibraryUse struct {
	Application Application `json:"application"`
	Service     string      `json:"service"`
	Library     string      `json:"library"`
	Version     string      `json:"version"`
	At          time.Time   `json:"at"`
}

// LibraryAnswer è la risposta a «dove usiamo questa libreria?»: dove c'è, e dove non si può dire.
type LibraryAnswer struct {
	Uses []LibraryUse `json:"uses"`
	// Unknown: le applicazioni in uso di cui manca, anche solo per una parte, l'inventario dei componenti. Non comparire
	// fra gli usi, per loro, non vuol dire che la libreria non c'è.
	Unknown []UnlistedApplication `json:"unknown"`
	Checked int                   `json:"checked"`
	More    bool                  `json:"more"`
}

// UnlistedApplication è un'applicazione di cui non si conoscono tutti i componenti. Services sono le parti senza
// inventario; vuoto se l'applicazione non ha nessuna parte collegata.
type UnlistedApplication struct {
	Application Application `json:"application"`
	Services    []string    `json:"services"`
}

const libraryLimit = 500

// WhereIsLibrary cerca una libreria, per parte del nome e versione esatta facoltativa, nell'ultimo inventario di ogni
// componente delle applicazioni che chi guarda può vedere.
func (s *Service) WhereIsLibrary(ctx context.Context, tx pgx.Tx, actor engine.Actor, name, version string) (*LibraryAnswer, error) {
	if name = strings.TrimSpace(name); utf8.RuneCountInString(name) < 2 {
		return nil, engine.InvalidValue("q", "scrivi almeno due lettere del nome")
	}
	apps, err := s.load(ctx, tx, actor, Filter{Everything: true, Mine: !canReadAll(actor)})
	if err != nil {
		return nil, err
	}
	sc, q := newScope(apps), posturesql.New(tx)
	rows, err := q.LibraryUse(ctx, posturesql.LibraryUseParams{Ids: sc.ids, Q: name, Version: strings.TrimSpace(version)})
	if err != nil {
		return nil, err
	}
	known, err := q.ApplicationsWithInventory(ctx, sc.ids)
	if err != nil {
		return nil, err
	}
	out := &LibraryAnswer{Uses: []LibraryUse{}, Unknown: []UnlistedApplication{}, More: len(rows) == libraryLimit}
	for _, r := range rows {
		out.Uses = append(out.Uses, LibraryUse{Application: *sc.byID[r.ApplicationID], Service: r.Service, Library: r.Library, Version: r.Version, At: r.ReceivedAt})
	}
	missing := map[string][]string{}
	for _, k := range known {
		missing[k.ApplicationID] = k.Unlisted
	}
	for _, a := range apps {
		services, linked := missing[a.ID]
		switch {
		case linked && len(services) == 0:
			out.Checked++
		case a.inUse:
			out.Unknown = append(out.Unknown, UnlistedApplication{Application: a, Services: append([]string{}, services...)})
		}
	}
	return out, nil
}
