// Package change è il change di esercizio come elemento con processo.
//
// Ogni riga dell'anagrafica `changes` (kind «change») ha il suo elemento di tipo «change», nello spazio CHG:
// classe, impatto ed esposizione (da cui il rischio), finestra, strategia di rollback, osservazione dopo il
// rilascio e consegna all'esercizio. Il processo è
//
//	Registrato → In autorizzazione → Autorizzato → In attuazione → In osservazione → Consegnato all'esercizio → Chiuso
//
// con Respinto, Annullato e Rollback eseguito fuori percorso. Il modulo:
//   - segna l'autorizzazione sull'anagrafica (devsecops.SetChangeAuthorized) quando il change entra in
//     «Autorizzato», con la via giusta (modello standard, responsabile, CAB, CAB ristretto), e la toglie se è
//     respinto o annullato: è ciò che il gate «change approvato» legge, anche senza richiesta;
//   - dà un elemento a ogni change che nasce da un rilascio, un deploy o un piano (evento
//     devsecops.EventChange) e, la prima volta in un'organizzazione, a quelli che già c'erano;
//   - porta il change in attuazione e in osservazione quando un rilascio riesce in produzione (evento
//     devsecops.EventChangeInProduction);
//   - tiene le verifiche dopo il rilascio (change_verifications) e ne fa fatti per i passaggi;
//   - espone i fatti del change a condizioni e cancelli, e lascia agli altri moduli l'aggancio per i modelli
//     standard (ModelCheck) e altri fatti (engine.Service.Facts accetta più fornitori per tipo).
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package change
