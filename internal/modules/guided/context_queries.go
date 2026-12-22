// Package guided contiene le query della guida alla stesura delle richieste: bozze, modifiche,
// collaboratori e corrispondenze con il catalogo delle applicazioni.
package guided

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/guided/internal/guidedsql"
	"regia/internal/platform/sqlval"
)

// Match è un'applicazione o una capacità del catalogo vicina al testo della bozza.
type Match struct {
	App        string `json:"app"`
	Code       string `json:"code"`
	Key        string `json:"key"`
	Capability string `json:"capability"`
	Confirmed  bool   `json:"recorded"`
	Via        string `json:"via,omitempty"`
}

// CatalogMatches cerca nel catalogo condiviso gli oggetti attivi vicini ai termini; haystack è il testo
// in minuscolo con i delimitatori sostituiti da spazi (e uno spazio ai due capi), request la richiesta
// approvata da cui partire («» se non c'è). In assenza di codice si usa la chiave del catalogo anche
// per i legami: una dipendenza deve restare riconducibile alla sola applicazione visibile. Contano solo
// i titoli di oggetti attivi del catalogo condiviso; i legami diretti della domanda approvata
// prevalgono sulla somiglianza del testo.
func CatalogMatches(ctx context.Context, tx pgx.Tx, terms []string, haystack, request string) ([]Match, error) {
	rows, err := guidedsql.New(tx).CatalogMatches(ctx, guidedsql.CatalogMatchesParams{Terms: terms, Haystack: haystack, Request: request})
	if err != nil {
		return nil, err
	}
	out := make([]Match, len(rows))
	for i, r := range rows {
		out[i] = Match{App: r.App, Code: r.Code, Key: sqlval.Deref(r.Key), Capability: r.Capability, Confirmed: r.Recorded, Via: r.Via}
	}
	return out, nil
}
