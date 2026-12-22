package core

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/coresql"
)

// Riservatezza delle applicazioni in DevSecOps.
//
// Un'applicazione riservata porta con sé tutto ciò che le appartiene: servizi, rilasci, piani,
// installazioni, rilievi. Chi non la vede non deve trovarne traccia in elenchi, schede e conteggi,
// né poterci scrivere: la risposta è la stessa di un identificativo che non esiste.
//
// Il filtro si mette dove si legge per una persona, non nei caricamenti condivisi con ciò che
// arriva dalle pipeline: un invio deve trovare il suo servizio e il suo piano anche se il titolare
// del token non è fra chi vede l'applicazione. Nelle query si scrive la condizione su
// confidential_root_id dell'elemento applicazione; dove la query non la può portare si usano
// le funzioni di questo file sulle righe già lette.

// HiddenApps restituisce, fra le applicazioni indicate, quelle riservate che la persona per cui si
// legge non vede. Senza persona (lavoro di sistema) non ne nasconde nessuna.
func HiddenApps(ctx context.Context, tx pgx.Tx, ids []string) (map[string]bool, error) {
	return hiddenSet(ids, func(clean []string) ([]string, error) {
		return coresql.New(tx).HiddenApplications(ctx, clean)
	})
}

// HiddenServices restituisce, fra i servizi indicati, quelli di un'applicazione riservata che la
// persona per cui si legge non vede. Un servizio senza applicazione non è mai nascosto.
func HiddenServices(ctx context.Context, tx pgx.Tx, ids []string) (map[string]bool, error) {
	return hiddenSet(ids, func(clean []string) ([]string, error) {
		return coresql.New(tx).HiddenServices(ctx, clean)
	})
}

// AppReadable risponde engine.ErrNotFound se l'applicazione è riservata e nascosta a chi legge:
// per le schede e per le scritture, prima di toccare qualunque dato. Un identificativo vuoto passa.
func AppReadable(ctx context.Context, tx pgx.Tx, appID string) error {
	return readable(HiddenApps(ctx, tx, []string{appID}))
}

// ServiceReadable è AppReadable per l'applicazione di un servizio.
func ServiceReadable(ctx context.Context, tx pgx.Tx, serviceID string) error {
	return readable(HiddenServices(ctx, tx, []string{serviceID}))
}

func readable(hidden map[string]bool, err error) error {
	if err != nil {
		return err
	}
	if len(hidden) > 0 {
		return engine.ErrNotFound
	}
	return nil
}

// hiddenSet toglie vuoti e doppioni prima della lettura: gli elenchi arrivano da righe che
// ripetono la stessa applicazione e da riferimenti facoltativi.
// VisibleHistory toglie dalla storia di un elemento le voci di rilascio di un servizio che appartiene a
// un'applicazione riservata nascosta a chi legge. La richiesta o il change si vedono per conto loro,
// ma la voce porta il nome del servizio e la versione uscita.
func VisibleHistory(ctx context.Context, tx pgx.Tx, items []engine.Activity) ([]engine.Activity, error) {
	names := make([]string, 0, len(items))
	for _, a := range items {
		names = append(names, releasedService(a))
	}
	hidden, err := hiddenSet(names, func(clean []string) ([]string, error) {
		return coresql.New(tx).HiddenServiceNames(ctx, clean)
	})
	if err != nil || len(hidden) == 0 {
		return items, err
	}
	return slices.DeleteFunc(items, func(a engine.Activity) bool { return hidden[releasedService(a)] }), nil
}

// releasedService dà il nome del servizio di una voce di rilascio, vuoto per le altre voci.
func releasedService(a engine.Activity) string {
	if a.Kind != "release" {
		return ""
	}
	// La storia dà il contenuto già letto dal JSON, senza tipo: lo si rilegge con il solo campo che serve.
	raw, err := json.Marshal(a.Added)
	if err != nil {
		return ""
	}
	var payload struct {
		Service string `json:"service"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return ""
	}
	return payload.Service
}

func hiddenSet(ids []string, read func([]string) ([]string, error)) (map[string]bool, error) {
	clean := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "" })
	slices.Sort(clean)
	clean = slices.Compact(clean)
	if len(clean) == 0 {
		return nil, nil
	}
	found, err := read(clean)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(found))
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}
