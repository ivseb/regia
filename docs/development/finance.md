# Budget e costi (modulo `finance`)

Il modulo `finance` tiene tutto ciò che riguarda il denaro: esercizi, categorie e fonti, versioni del budget con approvazione, trasferimenti, voci di costo (a mano e da CSV), ore con tariffe, valute con cambi storici, totali per richiesta, earned value e il **budget gerarchico** (unità dell'organizzazione, periodi, stanziamenti a cascata, ripartizione, chiusura di periodo). Serve alla finanza che governa il budget, a chi chiede e gestisce il budget di una richiesta o di un progetto, e a chi sviluppa i moduli che ne leggono i totali. La guida delle API è in [budget-api.md](../budget-api.md); le rotte della pagina Finanza e della richiesta sono elencate in [governance.md](governance.md#budget-e-costi-sdlc-md-10-passi-11-e-12); il collegamento all'albero del lavoro è in [budget-link.md](budget-link.md); le tranche e il giro dal demand sono in [demand-to-project.md](demand-to-project.md).

## Codice
- Pacchetto `internal/modules/finance` (`Service`, creato con `New` o `Register`):
  - `finance.go`: servizio, fatti per le condizioni, `CanRead`, `CanGovern`, valuta base e conversione (`convert`);
  - `structure.go`: impostazioni, esercizi, categorie, fonti, cambi, `Provision` (categorie e fonte di partenza, impostazioni, politiche `@budget` e `@budget_transfer`);
  - `budget.go`: versioni del budget, righe, invio, trasferimenti tra righe;
  - `chain.go`: una sola catena di approvazione per budget e richiesta;
  - `approved_amount.go`: approvare un importo più basso di quello presentato;
  - `fiscal_year_budget.go`: tetto dell'esercizio sul totale dei budget approvati;
  - `alloc.go`: periodi, nodi dell'albero, registro dei movimenti, numeri di ogni nodo, collegamento del budget di progetto;
  - `closing.go`: «Ripartisci» (anteprima e conferma), chiusura del periodo (il calcolo è in `internal/closeplan`, senza database);
  - `refund.go`: anteprima e restituzione dei soldi non usati quando si chiude un progetto;
  - `release.go`: i budget di un lavoro annullato tornano liberi, e si riprendono se riparte;
  - `works.go`: i soldi dell'esercizio, una riga per lavoro (richiesta e progetto insieme);
  - `org.go`: unità dell'organizzazione, persone con ruolo, import CSV;
  - `costs.go`: voci di costo, tariffe, ore (`worklogs_work.go` ne calcola il costo dalle ore del lavoro);
  - `importcsv.go`, `import_hours.go`: import CSV dei costi e delle ore (la lettura del foglio è in `internal/importsheet`);
  - `totals.go`: totali di una richiesta;
  - `overrun.go`: sforamento; `alerts.go`: avvisi di fine periodo; `ev.go`: earned value e job giornaliero `RunDaily`.
- Rotte: `internal/api/finance/finance.go` (`/api/v1/finance/*`, `/api/v1/demand/requests/{ref}/finance` e `/ev`), `internal/api/finance/request_budget.go` (`/api/v1/demand/requests/{ref}/budget`), `internal/api/finance/budget.go` (`/api/v1/org/*`, `/api/v1/budget/*`, `PUT /finance/budgets/{id}/allocation`), `internal/api/finance/budget_amount.go` (`PUT /approvals/steps/{id}/approved-amount`), `internal/api/finance/budget_approvals.go` (`GET /approvals/steps/{id}/budget`).
- Migrazioni: tabelle di base in `0001_schema.sql`; `0016_budget_costi.sql`, `0050_budget_gerarchico.sql`, `0053_budget_ui.sql`, `0080_ore_da_csv.sql`, `0245_budget_nodo_proposto.sql`, `0271_budget_catena.sql`, `0278_budget_importo_approvato.sql`, `0407_budget_a_tranche.sql`.
- Web: `web/src/pages/finance/Finance.tsx`, `RequestFinance.tsx`, `SummaryBudget.tsx`, `BudgetChiDecide.tsx`, `BudgetInDecision.tsx`, la cartella `web/src/pages/budget/` (`BudgetTree`, `ClosePeriod`, `MyBudget`, `OrgConfig`, `RestituzioneBudget`…); client nel file `web/src/api/index.ts`.
- Testi: `web/src/i18n/{it,en}/budget*.ts` (`budget`, `budget-catena`, `budget-collegamento`, `budget-importo`, `budget-ceiling`, `budget-ritiro`, `budget-tetti`, `budgetCheck`, `budgetDecisione`).
- Avvio: `regia serve` lancia `finance.RunDaily` (fotografie dell'earned value e avvisi di fine periodo, un minuto dopo l'avvio e poi ogni 24 ore). Nei tenant esistenti: `regia tenant provision --slug <tenant>`.

## Modello
- **Struttura:** `fiscal_years` (con `envelope_cents`, il plafond), `cost_categories` (natura capex/opex, provenienza interna o esterna, attiva), `funding_sources`, `exchange_rates` (cambio alla valuta base per data di validità), `finance_settings` (categoria del lavoro, esercizio del portafoglio, periodi, politica di fine periodo, soglia e organo dei trasferimenti, `free_allocation`, `warn_days`, `approval_mode`).
- **Budget:** `budgets` (versione di un elemento per un esercizio: richiesta, progetto, programma, portafoglio) con `budget_lines` (categoria, centro di costo, fonte, mese, importo) e `budget_transfers`. Tipi `requested`, `revised`, `forecast`; stati `draft`, `submitted`, `approved`, `superseded`.
- **Costi riservati:** `rates`, `cost_entries` (kind `actual` o `committed`; origine `manual`, `invoice`, `purchase_order`, `recurring`, più quelle da ore e da import), `work_logs`. Hanno una politica di riga restrittiva `finance_only`.
- **Aggregati visibili a chi vede la richiesta:** `cost_rollups` per mese e categoria, i totali del budget.
- **Import:** `import_profiles` (mappatura salvata, usata per le ore; i costi mandano la mappatura con il file) e `import_runs` (prova, conferma, annullamento).
- **Earned value:** `ev_snapshots`, con le impostazioni su `ext_project`.
- **Budget gerarchico:** `org_units` (un solo responsabile in `manager_id`) e `unit_members` (persone, con il segno di referente finanziario), `budget_periods`, `budget_allocations` (nodi), `budget_movements` (registro immutabile), `budget_closures`, `allocation_transfers`.
- **Processi di approvazione:** soggetti `budget` e `budget_transfer`, politiche `@budget` e `@budget_transfer`. Di partenza il budget fino a 50 000 va allo sponsor, fino a 250 000 a sponsor e PMO, oltre anche al comitato investimenti; un trasferimento fino a 10 000 non chiede approvazione, oltre la chiede al PMO.
- **Permessi:** `finance.read` (tariffe, singole voci, pagina Finanza), `finance.write` (budget, tariffe, import, plafond, periodi); `tenant.admin` governa come la finanza (`CanGovern`). Il revisore ha solo la lettura.

## Regole
- **Riservatezza:** le funzioni su tariffe e voci lavorano in una transazione aperta con `db.TenantOpts{Finance: true}`, che l'API apre solo dopo il controllo di `finance.read`. Senza, la RLS non restituisce nulla. Chi non ha il permesso vede soltanto aggregati. Un budget di una richiesta riservata mostra importi e stato ma non di chi è (`Restricted`).
- **Importi:** interi in centesimi (`*_cents`); nessun importo di nodo si scrive a mano, è la somma dei suoi movimenti. Valuta ISO a tre lettere; senza il cambio della data l'operazione è rifiutata («inserisci il cambio»).
- **Versioni del budget:**
  - si modificano solo le bozze; l'approvato si rivede con una nuova versione (`revised`);
  - non si crea una richiesta se ce n'è già una approvata (si crea una revisione), né una revisione senza approvato;
  - massimo 500 righe, importi non negativi, categorie attive, mese dentro l'esercizio, esercizio non chiuso;
  - l'invio chiede almeno una riga e nessun trasferimento in attesa;
  - chi ha preparato il budget non lo approva, nemmeno da sostituto.
- **Chiusura della catena:** il budget approvato sostituisce il precedente (`superseded`) e avvisa chi segue i budget (`Service.Changed`, usato dai progetti per confrontare con la baseline).
- **Catena unica** (`approval_mode`): con `together` chi approva il budget approva anche la richiesta, una volta sola. Si salta solo il passo il cui approvatore ha già approvato il budget, e vale solo se la catena del budget ha avuto almeno una decisione di una persona. Con `separate` le approvazioni restano due. Le organizzazioni nuove partono da `together`, quelle esistenti da `separate`.
- **Importo approvato:** chi decide l'ultimo passo può indicare un importo più basso, maggiore di zero; le righe si riducono e il totale presentato resta in `presented_cents`.
- **Plafond:** all'invio e alla chiusura della catena il totale dei budget approvati dell'esercizio, più questo (esclusa la versione dello stesso elemento), non supera il plafond.
- **Stanziamenti:** la somma dei figli non supera il padre; un nodo non scende sotto l'impegnato, né sotto ciò che è già promesso ai budget approvati, né diventa negativo; un elemento non si ripartisce ulteriormente; il budget di progetto collegato a un nodo non supera lo stanziamento disponibile. La radice non si archivia, un nodo si archivia solo se è a zero, senza figli e senza budget collegati.
- **Periodi:** la suddivisione dell'esercizio (anno, semestre, trimestre, mese) non cambia se ci sono già stanziamenti o il plafond è registrato. In un periodo in chiusura modifica solo la finanza; in uno chiuso nessuno, e non arrivano più costi.
- **«Ripartisci»:** modi `equal`, `percent`, `previous`, `requests`; massimo 300 destinatari, senza ripetizioni, che devono essere figli del nodo; le percentuali non superano 100%; l'anteprima precede la conferma.
- **Chiusura del periodo:** passa per «in chiusura» e poi «chiuso». Con la politica `return` il residuo torna al padre, con `carry` si riporta al periodo successivo (il riporto chiede l'approvazione esplicita), con `lapse` decade. La chiusura si annulla; se ha passato dei soldi al periodo successivo, solo finché lì non ci sono ripartizioni.
- **Trasferimenti tra nodi:** importo positivo e motivazione; i due nodi sono dello stesso periodo, visibili a chi li chiede, hanno un nodo in comune e non sono uno antenato dell'altro. Oltre la soglia (`transfer_threshold_cents`) decide l'organo scelto nelle impostazioni. Sotto la soglia decide il responsabile del nodo comune più vicino; se chi chiede è già quel responsabile, il trasferimento vale subito solo con la ripartizione libera attiva (`free_allocation`) o se chi chiede è la finanza; se non c'è nessun responsabile può chiederlo solo la finanza.
- **Costi:** una voce ha categoria, importo, valuta e data; il numero del documento è unico per fornitore; le voci da ore si tolgono eliminando le ore. Una fattura può indicare il suo ordine (`order_id`): il trigger `cost_entries_draw_order` tiene sull'ordine il fatturato e `cost_rollups` conta dell'ordine solo il residuo (`cost_entry_weight`), zero se è chiuso (`order_closed`). Dopo ogni voce, `noteOverrun` controlla se speso e impegnato superano il budget approvato e avvisa una volta per importo approvato project manager, sponsor e referente di business.
- **Lavoro annullato:** quando una richiesta o un progetto entra in una fase di categoria `cancelled`, l'approvazione in attesa si ritira e i budget approvati degli esercizi e dei periodi non chiusi passano a `released`: non contano in nessuna somma, che usa `status = 'approved'`. Speso e ordinato restano sull'area. Se il lavoro riparte il budget torna `approved` da solo, ma solo se area ed esercizio hanno ancora i soldi.
- **Restituzione:** «Chiudi il progetto e libera i suoi soldi» riporta al padre `stanziato − ripartito ai figli − (consuntivo + ordini ancora da fatturare)` per ogni nodo dell'elemento in un periodo non chiuso, in un solo gruppo di movimenti, e libera i budget presi direttamente da un'area.
- **Quanto vale una voce:** l'importo scritto più i soldi arrivati meno quelli spostati altrove. Chi somma budget approvati usa `budget_line_effective(id, amount_cents)`, mai il solo `amount_cents`. Spostare soldi verso un lavoro pagato da un'altra area controlla che quell'area li abbia, alla richiesta e alla decisione.
- **In approvazione:** una revisione in attesa pesa sull'area e sull'esercizio solo per quanto aggiunge a ciò che il lavoro usa già (`workMoney.more`).
- **Ordini in un'altra valuta:** le fatture nella valuta dell'ordine lo scalano al cambio dell'ordine (`cost_order_invoiced`), così a saldo il residuo è zero.
- **Earned value:** opzionale per progetto. Vale per tutto il lavoro, cioè il progetto e le sue richieste: BAC è il budget di baseline o l'approvato, AC il consuntivo. PV segue le date e le stime dei work package, o degli impatti della richiesta finché il progetto non ne ha; EV segue il metodo (`percent_complete`, `milestones`, `work_packages`). A schermo si accende e si legge nella Panoramica del progetto, dentro «Budget e costi» (`WorkValue.tsx`): le frasi le compone `value-model.ts`. Lo legge chi vede il budget del progetto.
- **Avvisi di fine periodo:** a `warn_days` giorni dalla chiusura chi è responsabile di un'unità con residuo non impegnato riceve una notifica, una volta per periodo e nodo.
- **Fatti per le condizioni** (sul tipo `business_request`): `approved_budget`, `actual`, `budget_consumption`.

## Prove
- Integrazione: `internal/itest/finance_test.go`, `finance_budget_test.go`, `finance_budget2_test.go`, `finance_budget_catena_test.go`, `finance_budget_amount_test.go`, `finance_budget_fiscal_year_test.go`, `finance_budget_ceilings_test.go`, `finance_budget_transfers_test.go`, `finance_budget_tranche_test.go`, `finance_budget_link_test.go`, `finance_budget_proposal_test.go`, `finance_budget_conditions_test.go`, `finance_budget_help_test.go`, `finance_budget_over_node_test.go`, `finance_ranking_budget_fiscal_year_test.go`, `finance_hours_import_test.go`, `admin_decides_approvals_test.go`.
- Browser (`web/e2e/governance`): `budget-tree.spec.ts`, `budget-chain.spec.ts`, `budget-amount.spec.ts`, `budget-path.spec.ts`, `budget-tranche.spec.ts`, `budget-link.spec.ts`, `budget-over-node.spec.ts`, `admin-budget.spec.ts`.
