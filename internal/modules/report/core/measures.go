package core

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// MeasureParam è un parametro dichiarato.
type MeasureParam struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Options []string `json:"options,omitempty"`
	Default any      `json:"default,omitempty"`
}

// MeasureEnv è ciò che una misura riceve oltre ai parametri.
type MeasureEnv struct {
	Period Period
	Loc    *time.Location
	Now    time.Time
	// BreakdownField: il campo per cui scomporre, se l'indicatore lo chiede e la misura lo supporta.
	BreakdownField string
}

// MeasureResult è il risultato: un conteggio e, per le misure con un'età, media e massimo.
type MeasureResult struct {
	Count float64
	Avg   *float64
	Max   *float64
	// Nothing: nell'organizzazione non c'è ancora niente di ciò che si misura; uno zero sembrerebbe un cattivo risultato.
	Nothing bool
	// Parts: il conteggio per valore del campo di scomposizione.
	Parts map[string]float64
}

// Measure è una voce del catalogo.
type Measure struct {
	Name   string
	Params []MeasureParam
	// Breakdown: la misura sa scomporre per un campo.
	Breakdown bool
	// Stock: misura lo stato di adesso, non un flusso nel periodo (il periodo non la limita).
	Stock bool
	// Read è il permesso che serve per leggere i dati contati; vuoto = basta leggere gli elementi.
	Read string
	// Missing dice quali parametri mancano per poterla calcolare.
	// I parametri sono una mappa libera: ogni misura dichiara i suoi e l'utente li compila nell'indicatore.
	Missing func(params map[string]any) []string
	Run     func(ctx context.Context, tx pgx.Tx, env MeasureEnv, params map[string]any) (MeasureResult, error)
}

// MeasureCatalog è il catalogo delle misure degli indicatori: nasce con quelle di serie e gli altri moduli
// vi aggiungono le proprie all'avvio, perciò si legge e si scrive sotto il suo blocco.
type MeasureCatalog struct {
	Mu sync.RWMutex
	M  map[string]Measure
}

// PeriodBounds sono gli estremi in cui limitare un flusso; senza periodo (adesso) nessun limite.
func (e MeasureEnv) PeriodBounds() (from, to time.Time) {
	if !e.Period.Bounded() {
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), e.Now.AddDate(100, 0, 0)
	}
	return e.Period.bounds(e.Loc)
}
