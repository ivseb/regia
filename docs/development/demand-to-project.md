# Dal demand al progetto (modello di avvio)

Il pacchetto non ha tabelle né rotte proprie. È un **modello di avvio**: una funzione, `Apply`, che porta in un'organizzazione il percorso «richiesta → candidata → messa a punto → verifica del budget → portafoglio → progetto → esecuzione». La richiesta diventa un progetto (e può averne altri), che parte solo se il costo pianificato sta nel budget approvato. Lo applica chi amministra dall'avvio guidato. Per chi sviluppa: serve a capire quali processi, ruoli, campi e politiche il modello scrive, e cosa fare quando si cambiano. Contesto: [demand.md](demand.md), [projects.md](projects.md), [budget-link.md](budget-link.md), [first-setup.md](first-setup.md).

## Codice
- Pacchetto `internal/modules/demandproject`:
  - `demandproject.go`: `Apply`, i passi, le trasformazioni dei processi (`RequestDefinition`, `ProjectDefinition`) e il modello di pagina del BR;
  - `tranche.go`: accende il «budget a tranche».
- Chi lo chiama: `internal/api/setup/setup_models.go` (`runModelAs`, `demandProjectDeps`), con la chiave del modello `demand_project` (`ModelKey`). Il modello accende i moduli `demand`, `work` e `knowledge`.
- Rotte (`internal/api/setup/setup.go`, tutte per `tenant.admin`): `GET /api/v1/setup/models`, `GET|POST /setup/models/{key}` (anteprima e applicazione), `GET /setup/applied`, `GET /setup/applied/processes/{key}` (anteprima del ripristino).
- Il resto del giro vive altrove: la nascita del progetto dalla richiesta in portafoglio e lo sblocco a tranche del budget sono in `internal/modules/projects` (`FactStartedProjects`, `FactOpenProjects`, `EnsureTranches`, `ActionRegisterInPortfolio`); il congelamento della richiesta in `internal/modules/demand` (`EnsureFreeze`, `AskFields`).
- Web: `web/src/pages/setup/Setup.tsx`; testi `web/src/i18n/{it,en}/settings-first-setup.ts` e correlati.

## Modello
Tutto è configurazione; il codice dei moduli non conosce i nomi delle fasi né dei ruoli: li riconosce dal significato (`engine.Meaning*`) e dalle capacità del ruolo.

`Apply` esegue nove passi, in quest'ordine, tutti idempotenti («crea se manca, non tocca ciò che c'è»):
1. **Ruoli:** `project_pmo` («PMO di progetto», ruolo unico, pianifica e gestisce i documenti, nominato dagli organi di governo esistenti e da `investment_committee`) e `area_pm` («PM d'area»). Il PMO si aggiunge ai ruoli proposti sul progetto.
2. **Campi «cosa si chiede»** sul tipo richiesta (`demand.AskFields`), in markdown.
3. **Campo «Dimensione del progetto»**, con la chiave e i valori del processo regolato (`regolato.SizeField`), se manca.
4. **Politica di approvazione** «Approvazione dello stage-gate (verifica del budget)» sulla fase «Verifica del budget». È la gemella di quella della fase di approvazione di oggi (stesse soglie e approvatori) con gli esiti sul nuovo percorso; se manca ne nasce una con lo sponsor.
5. **Processo della richiesta** (`demand_standard`).
6. **Processo del progetto** (`project_standard`).
7. **Piano documentale:** modello di pagina `br_business_requirements`, spazio `PROG` («Documenti dei progetti») e riga `requisiti_business` del piano (autore `business_owner`, approvano `project_pmo` o `project_manager`).
8. **Congelamento** della richiesta in portafoglio (`request_frozen_in_portfolio`): si cambia solo il budget.
9. **Budget a tranche** (`budget_tranches`): il budget approvato di un progetto si sblocca a mano, un importo alla volta.

I passi 8 e 9 sono impostazioni: se l'organizzazione non le ha mai scelte si accendono; chi le ha spente non le ritrova accese riapplicando.

**Processo della richiesta** dopo il modello: Bozza → Candidata → In messa a punto → Verifica del budget → In portafoglio → In esecuzione → Chiusa; fuori percorso Respinta, Ritirata, Rimandata, Sospesa e Progetto annullato. Triage, valutazione e prioritizzazione diventano una sola fase.

**Processo del progetto** dopo il modello: parte da «Disegno», poi pianificazione, «In attesa del business» e esecuzione.

**Cancelli aggiunti** (chiave: significato):
- richiesta: `stima_nel_tempo` (periodo indicato, per entrare in «Verifica del budget»), `progetto_partito` (per andare in esecuzione), `progetto_chiuso` (per chiudersi);
- progetto: `coordinatore` (PMO di progetto o project manager nominato), `dimensione_indicata`, `parti_accettate` (ogni area ha accettato la sua parte: avvisa e chiede conferma, non blocca), `costo_nel_budget` (costo pianificato ≤ budget approvato, o nessun budget), `referente_business` (chi rappresenta il business è nominato).

**Regole di processo aggiunte:** `dp_progetto_annullato` (richiesta torna a chi governa la domanda), `dp_valuta_<tipo>` (entrando in pianificazione si aprono le valutazioni dei work package, con la condizione propria: criticità alta o critica per la `security_review_wp`, dati personali o particolari per la `application_dpia`; non si aggiunge se il processo del progetto apre già valutazioni sul progetto intero, come nel modello regolato: la stessa domanda non si fa due volte), `dp_registra_in_portafoglio` (il progetto senza richiesta entra nel portafoglio all'esecuzione). Dalla richiesta si tolgono i cancelli e le regole che chiedono valutazioni tecniche: stanno sul progetto.

## Regole
- **Il processo si riconosce dal significato.** `RequestDefinition` chiede fasi con i significati `draft`, `submitted`, `assessment`, `approval`, `approved`, `execution` e una fase «done»; altrimenti il processo è lasciato com'è e il motivo va in `Result.Skipped`. Le fasi del percorso principale senza significato né rinomina sono tolte dal percorso e i loro passaggi cadono.
- **Prima applicazione:** richieste e progetti già avviati restano sulla versione con cui sono partiti.
- **Riapplicazione:** si riconosce dalla fase marcatore («In portafoglio» per la richiesta, «Disegno» per il progetto). Si aggiungono solo i cancelli e i passi che il modello ha preso dopo, e chi è ancora in corsa passa alla versione corretta; chi ha finito resta dov'è.
- **Bozza aperta:** se il processo ha una bozza non pubblicata non si tocca (`Skipped`).
- **Cancelli e passi** si aggiungono una volta sola: se l'organizzazione li ha già, restano come li ha lasciati.
- **Più progetti:** il primo nasce entrando in portafoglio e porta budget e interventi della richiesta; altri si aggiungono a mano dalla Sintesi o dal Piano della richiesta, con piano e conti propri. La richiesta si chiude, o torna a chi governa la domanda, solo quando nessun progetto è più aperto.
- **Progetto annullato:** se la richiesta non ha altri progetti aperti va nella fase fuori percorso «Progetto annullato»; da lì si chiude oppure torna in portafoglio, e rientrando, se nessun progetto è rimasto vivo, ne nasce uno nuovo (l'annullato resta tra i collegamenti). Chi può farlo è scritto nel processo e si cambia dall'editor.
- **Costo nel budget:** il cancello `costo_nel_budget` blocca il passaggio da pianificazione a esecuzione. Il messaggio dice di stimare le parti, ridurre il perimetro o chiedere una nuova versione del budget.
- **Lingua:** i nomi creati dal modello dipendono dalla lingua dell'organizzazione (`pick`).
- **Risposta:** `Result.Items` elenca ciò che è nuovo e ciò che c'era già; è l'anteprima mostrata a chi amministra.

## Prove
- Integrazione: `internal/itest/demand_model_project_test.go`, `finance_budget_tranche_test.go`, `demand_request_stalled_test.go`, `setup_test.go`, `projects_amendments_test.go`.
- Browser: `web/e2e/projects/canceled-project.spec.ts`, `web/e2e/governance/budget-tranche.spec.ts`, `web/e2e/setup/first-setup.spec.ts`.
