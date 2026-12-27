# L'area che paga un budget, dall'interfaccia

API: `docs/budget-api.md`, sezione «Budget di progetto».

## Cosa c'è

- **«Area che paga»** (`web/src/pages/budget/BudgetSource.tsx`), nella pagina con tutti i budget di un lavoro (`/finance?request=<chiave>`, `web/src/pages/finance/Budgets.tsx`):
  - nel dettaglio del budget (`BudgetDetail.tsx`): scegliendo un'area si collega subito (`PUT /finance/budgets/{id}/allocation`); «Togli l'area» chiede conferma;
  - in «Nuovo budget» (`NewBudget.tsx`): l'area si sceglie prima di creare la bozza (`allocation_id` nella creazione).
- **Soldi spostati tra le voci** (`LineMoves.tsx`): dalle voci del budget approvato a un'altra voce, dello stesso lavoro o di un altro con un budget approvato nell'esercizio; prima di mandare si legge chi deve dire di sì.
- **Numeri prima dell'invio:** stanziato del nodo, impegnato dagli altri budget approvati, disponibile, quanto il budget ne userebbe (le righe senza mese e quelle dei mesi del periodo del nodo, calcolate sulle righe in modifica) e quanto resterebbe. Se supera il disponibile compare l'avviso `link-exceeds`. Una previsione a finire non impegna e non avvisa. Il controllo vero resta quello del servizio, all'invio e all'approvazione.
- **Solo lettura** senza `finance.write`: il nodo scelto e i suoi numeri; se l'area è nascosta dalla RLS si legge «Un'area che non puoi vedere».
- **Nella scheda della richiesta** (Dettagli → «Budget e costi», `web/src/pages/budget/BudgetSheet.tsx`): il budget si scrive lì, con `GET/PUT/DELETE /demand/requests/{ref}/budget` (`request_sheet.go`). Lo scrivono la finanza, chi ha aperto la richiesta finché non è conclusa e chi ci ha un ruolo che ne scrive i dati (`CapEditsDemand`); poter modificare gli elementi dell'organizzazione non basta. Chi scrive vede solo le aree da cui i soldi possono venire: quelle della catena del reparto richiedente, tutte se segue la finanza. `action` è `save`, `send` (approvazione) o `ask` (chiede per l'area ciò che manca, tolto quanto è già stato chiesto). Una voce che c'era già tiene mese, centro di costo e fonte.
- **Dal lato dell'area:** in «Aree» la riga aperta (`YearAreas.tsx`) elenca le richieste che usano i suoi soldi.

## Dati

- `GET /budget/element-allocations` (vedi l'API) è l'unico endpoint nuovo o cambiato; le opzioni vengono dal database con la RLS dell'utente, quindi un utente vede solo i nodi delle sue aree e il percorso, senza il budget dell'anno che non è un'area, si ferma alla prima area nascosta (un responsabile di reparto vede «Sviluppo», non «Direzione IT»).
- Si propongono solo i nodi dell'elemento del budget, in periodi dello stesso esercizio, non archiviati e non chiusi (resta anche il nodo già collegato, se il periodo si è chiuso).
- `NodeBudget` nel tree ha ora `element_key`, `element_title` e `committed_cents`. Nessuna migrazione.

## Test

- Go: `go test -tags devtools ./internal/itest -run 'TestBudgetOpzioniCollegamento|TestBudgetImpegno'` (opzioni, percorso per profilo, area estranea, esercizio estraneo, budget collegato e approvato, scollegamento).
- e2e: `web/e2e/governance/budget-link.spec.ts` (scelta dell'area dalla scheda della richiesta, creazione con nodo, residuo e avviso, scollegamento con conferma e annullamento, ricollegamento, scheda del nodo, invio rifiutato oltre il nodo, 375 px).

- **Nella Panoramica del progetto** (`web/src/pages/projects/ProjectBudget.tsx`): gli stessi cinque numeri della richiesta, con il rimando alla richiesta dove il budget si scrive; un progetto senza richiesta mostra a chi vede la finanza lo stesso `BudgetSheet`.

## Non fatto

- Spostare un budget approvato da un nodo a un altro con un solo passaggio (si scollega e si ricollega; il servizio ricontrolla lo stanziamento).
