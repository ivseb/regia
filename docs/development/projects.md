# Progetti: piano del PM, modi di consegna, Panoramica, baseline, fornitori, programmi, budget, status report e portafoglio

La richiesta dice perché e quanto, il progetto come, quando e chi, l'epic cosa fa un team. Le due viste si toccano nel work package.

- Backend: `internal/modules/projects` (modulo `projects`), motore del Gantt in `internal/modules/planning/graph.go`, epic dei work package in `internal/modules/work/epic/epic.go`.
- API: `internal/api/projects/projects.go`.
- Schema: `migrations/0000_baseline.sql`; il passo 5 usa `budgets`, `status_reports` ed `ext_project` come sono.
- Interfaccia: `web/src/api/projectsApi.ts`, `web/src/pages/projects/` (passo 4: `SupplierPanel.tsx`, `ProgramOverview.tsx`), schede in `web/src/pages/elements/ElementPage.tsx`.
- Testi: area `progetti` (`projects.ts` schede, `projects-pm.ts` Panoramica, tabelle ed elenco, `projects-plan.ts` Gantt, `projects-entries.ts` scheda della voce e impostazioni, `projects-baseline.ts` baseline, tolleranze e change request, `projects-suppliers.ts` SAL, deliverable e conflitti, `projects-programs.ts` programmi, `work-projects.ts` notifiche) ed `errors-projects.ts`.
- Passo 5: `internal/modules/projects/part/incoming.go` («In arrivo dai progetti»), `change/tolerance.go` e `plan/tolerance.go` (tolleranze del progetto), `internal/modules/report/status/project.go` (status report del progetto), `finance.ProjectTotals`; interfaccia `web/src/pages/projects/IncomingWork.tsx`, Panoramica (`BudgetBlock`, `ReportsBlock`), `StatusReportsTab kind="project"`, testi in `projects-budget-reports.ts`.
- Passo 6: `internal/modules/projects/program/deps.go` (dipendenze tra progetti), `part/appwork.go` (progetti sull'applicazione), `program/portfolio.go` (mappa dei semafori), contratto ICT in `supplier/supplier.go`, riepilogo sulla richiesta in `internal/modules/report/status/statusreport.go`; interfaccia `web/src/pages/projects/CrossDeps.tsx`, `ApplicationProjects.tsx`, `PortfolioMap.tsx`, roadmap in `Roadmap.tsx`, testi in `projects-dependencies-roadmap.ts`.
- Test: `internal/itest/projects_dependencies_test.go` e `web/e2e/projects/cross-project-dependencies.spec.ts` (passo 6), `internal/itest/projects_budget_change_request_test.go` (passo 5), `web/e2e/projects/status-report-tolerances.spec.ts`, `internal/itest/projects_test.go`, `internal/itest/projects_baseline_test.go`, `internal/itest/projects_suppliers_test.go`, `internal/modules/projects/change/baseline_test.go`, `internal/modules/projects/supplier/supplier_test.go`, `internal/modules/planning/graph_test.go`, `web/e2e/progetti*.spec.ts` (passo 4: `projects-suppliers.spec.ts`).

## Dati

| tabella | cosa |
| --- | --- |
| `ext_project` | modello (`agile`, `waterfall`, `mixed`, `contract`), programma, tolleranze del progetto (facoltative: `null` = quelle del tenant) |
| `project_requests` | legami tra richieste e progetti, molti a molti. `carries_request_scope`: il progetto porta budget e interventi della richiesta, e per ogni richiesta è uno solo. `creation_key`: la chiave con cui è nato un progetto aggiuntivo |
| `plan_phases` | fasi del piano con `gate_enabled`, `gate_status` (`open`, `pending`, `approved`, `rejected`) e la richiesta di approvazione |
| `ext_work_package` | progetto, fase, `delivery_mode` (`agile`, `waterfall`, `supplier`), applicazione, team, fornitore (`ict_provider`), stima, peso manuale, impatto d'origine; passo 4: `supplier_updates` (il contatto del fornitore dichiara da sé), contratto (`contract_ref`, `contract_amount_cents`, `contract_currency`); passo 6: `contract_id`, il contratto del registro ICT (`ict_contracts`), facoltativo |
| `project_dependencies` | passo 6: il progetto (`project_id`) o una sua voce (`item_id`) ha bisogno della milestone di un altro progetto (`milestone_id`) entro `need_by` (senza: l'inizio della voce); nota; `alerted_end` è la data della milestone già segnalata al PM |
| `ext_plan_activity` | attività di un work package a cascata, con stima e percentuale corrente |
| `ext_milestone` | c'era dallo schema di partenza senza uso: aggiunti progetto, fase, work package, flag contrattuale; `actual_date` è il giorno in cui è raggiunta, `baseline_date` è la data nella baseline in vigore |
| `ext_plan_progress` | avanzamento dichiarato storicizzato (voce, giorno, percentuale, nota, chi) |
| `project_settings`, `project_roles` | impostazioni del tenant (con le tolleranze `tolerance_days`, `tolerance_budget_pct`) e ruoli del progetto sopra il catalogo dei ruoli (`roles`) |
| `plan_baselines`, `plan_baseline_items` | baseline immutabili: numero per progetto, inviluppo, budget aggregato, chi e quando, change request d'origine; voci con chiave, titolo, fase, date e stima |
| `ext_progress_claim` | SAL (tipo `progress_claim`, figlio del work package): numero, data di riferimento, percentuale complessiva e/o importo del periodo, `status` (`submitted`, `accepted`, `rejected`, `withdrawn`), chi dichiara, chi decide e quando, nota della decisione |
| `ext_deliverable` | deliverable (tipo `deliverable`, figlio del work package): scadenza in `elements.due_at`, milestone facoltativa, `status` (`pending`, `delivered`, `accepted`, `rejected`, `cancelled`), consegna e decisione |
| `plan_conflicts` | conflitti già segnalati al team owner: una riga per coppia di work package (a < b) sulla stessa applicazione; sparisce quando il conflitto si risolve |
| `ext_change_request` | change request: `status` (`draft`, `pending`, `approved`, `rejected`, `withdrawn`), `origin` (`tolerance`, `manual`), motivo, baseline di partenza e nuova, piano proposto (`proposal`), scostamenti (`deviations`, senza titoli), motivo del blocco |

- **Date:** stanno in `elements.start_at` / `due_at`; la milestone ha inizio e fine uguali.
- **Dipendenze:** sono relazioni `depends_on` con `attrs` `{"kind": "fs"|"ss"|"ff", "lag": n}`, con il ritardo in giorni lavorativi.
- **Gerarchia:** il work package è figlio del progetto, l'attività del work package. La milestone è figlia del suo work package, se ce l'ha, altrimenti del progetto.

## Tipi e provisioning

`projects.Provision` (dopo `work.Provision`) crea:
- lo spazio `PRJ` con i tipi `program`, `project`, `work_package`, `plan_activity`, `milestone`, `deliverable`, `change_request` e `progress_claim` («SAL»). «Work package» e «SAL» sono i nomi di partenza, rinominabili in Configurazione → Tipi; la `0079` dà a tutti i tipi dei progetti il nome inglese (`system_type_label_en`);
- i processi di partenza (`starter/*.json`);
- i ruoli per oggetto mancanti (`operations_manager`; passo 4: `supplier_contact` «Contatto del fornitore», `program_manager`);
- i ruoli del progetto di default: business owner, PM e sponsor obbligatori ed ereditati; PMO facoltativo ed ereditato; responsabile operations facoltativo;
- le politiche di approvazione «Cancello di fase» e «Change request» del tipo `project`, che fanno decidere lo sponsor.

Il modulo si accende e si spegne per tenant (`projects`, prefissi API `projects`, `plan-items`, `plan-phases`, `plan-baselines`, `change-requests`, `progress-claims`, `deliverables`, `programs`). Il modello «Persona sola / home lab» lo accende.

### Perimetro della richiesta e lavoro di progetto

La migrazione `0418_perimetro_impatti.sql` distingue tre insiemi. Usa lo stesso criterio nei conteggi e negli elenchi di dettaglio.

- `ext_impact` conserva la decisione e lo storico.
- `scope_impacts` comprende anche `pending` e `verify` per l’analisi. Esclude `none`, elementi eliminati e stati di categoria `cancelled`.
- `delivery_impacts` limita il piano a `new`, `change`, `config` e `decommission`. Usa questa vista per stime, priorità operative, dipendenze di piano e creazione dei work package.

**Prova di coerenza.** Registra una modifica, una verifica e un’esclusione su tre applicazioni diverse. Controlla che la [vista di architettura](enterprise-architecture.md) creata dall’analisi includa due applicazioni e che il progetto erediti solo la modifica. Se l’intervento esce dal piano, verifica stime e date e riesamina con il PM eventuali work package già aperti. Vedi anche il [percorso utente](../guide/02-requests.md).

**Tenant esistenti:** `regia tenant provision --slug X` crea i tipi e porta nei progetti le richieste già approvate (migrazione dei dati del passo 1). Ogni impatto operativo considerato dal trasferimento diventa un work package agile con applicazione, team, stima, date, dipendenze fine→inizio e uno stato che segue quello dell'impatto. L'impatto resta in `ext_impact` e il work package lo cita (`impact_id`), quindi nessun dato si perde. Una richiesta già in un progetto non si tocca.

## Nascita del progetto

- **Dalla richiesta:** la richiesta approvata diventa direttamente il progetto. Lo fa il gancio sui passaggi (`afterTransition`), se `project_settings.auto_from_request` è acceso, che è il predefinito.
  - «Approvata» vuol dire un'approvazione dello stage-gate concessa, oppure una fase del percorso principale uguale o successiva all'esito `approve` della politica (predefinito «Pianificazione»).
  - Passano titolo, descrizione, finestra, i ruoli con `inherit_from_request`, le fasi del modello predefinito e gli interventi operativi come work package, nella fase «di realizzazione» del modello.
  - `POST /api/v1/demand/requests/{ref}/project` fa lo stesso a mano, ed è idempotente. `POST /api/v1/projects/{ref}/requests` fa confluire un'altra richiesta approvata in un progetto esistente.
  - **Altri progetti della stessa richiesta:** lo stesso `POST` con `additional_project_key` (un UUID scelto da chi chiama) e `title` crea un progetto in più, con testo, finestra, fasi e ruoli ereditati ma senza work package e senza budget della richiesta. Ripetere la chiamata con la stessa chiave restituisce lo stesso progetto. Si rifiuta (`conflict`) se la richiesta è conclusa o non ha un progetto vivo.
  - Il `GET` sullo stesso percorso elenca in `projects` i progetti che chi chiama può leggere (`project` è il primo: non annullato, e tra questi quello che porta budget e interventi) e dice se può crearne (`can_create`, `can_add`).
  - Budget e interventi passano a un altro progetto solo se quello che li portava è annullato, eliminato o scollegato: con `POST /projects/{ref}/requests`, oppure facendo rinascere il progetto della richiesta.
  - Chi deve sapere *quale* progetto conta per importi, interventi, change e autorizzazioni filtra su `carries_request_scope`; chi deve risalire alla richiesta (portale, documenti, requisiti, rischi) usa tutti i legami.
- **Da zero:** `POST /api/v1/projects {title, template, start?, end?, no_phases?}`. Chi lo crea ne è il PM.

| modello | fasi di partenza (cancello) |
| --- | --- |
| agile | Realizzazione, Rilascio |
| misto (predefinito) | Analisi, Realizzazione, Collaudo, Rilascio |
| a cascata | Analisi, Disegno, Sviluppo, Test, Collaudo (tutte con cancello), Rilascio |
| commessa | Gara, Esecuzione, Accettazione |

## Piano e Gantt

- `planning.Task` ha `Deps []Dep` (tipizzate) e `Milestone`. Senza `Deps` valgono le `DependsOn` degli impatti come fine→inizio: il piano della richiesta non cambia.
- `planning.Scheduler` (`NewScheduler`, `Move`, `Auto`, `Violated`, `CheckCycle`) è il motore comune.
- Regole del successore rispetto al predecessore, in giorni lavorativi e solo in avanti:

| tipo | regola |
| --- | --- |
| fs | inizio ≥ fine + 1 + ritardo; una milestone può cadere il giorno stesso della fine |
| ss | inizio ≥ inizio + ritardo |
| ff | fine ≥ fine + ritardo, con la durata mantenuta |

- Le voci annullate non si muovono.
- Il Gantt del frontend rispecchia le stesse regole nell'anteprima del trascinamento.

| API | cosa |
| --- | --- |
| `GET /projects/{ref}/plan` | fasi (con inviluppo e avanzamento) e voci |
| `POST /projects/{ref}/items` | nuova voce: `kind`, `phase_id`, `parent_id` per le attività, `delivery_mode`, team, applicazione, fornitore, stima, date, `depends_on` |
| `PATCH /plan-items/{id}`, `DELETE /plan-items/{id}` | modifica e cancellazione logica (con le attività) |
| `PUT /plan-items/{id}/schedule` | spostamento con cascata |
| `PUT /plan-items/{id}/dependencies` | sostituisce le dipendenze; niente cicli né voci di altri progetti |
| `POST /projects/{ref}/plan/auto` | date alle voci che non ne hanno |
| `POST /projects/{ref}/phases`, `PATCH`/`DELETE /plan-phases/{id}` | fasi |

**Permessi:**
- modifica il piano chi ha `element.write` o il ruolo `project_manager` o `pmo` sul progetto;
- avanzamento e date della singola voce li aggiorna anche il suo responsabile: l'assegnatario, o il `team_lead` della voce o del work package.

## Modi di consegna

- **Agile:** il processo del work package ha la regola «All'accettazione nasce l'epic» (`enter:Accettato`, quando `delivery_mode: agile`, azione `create_epic`).
  - `create_epic` vale anche sul `work_package`: crea l'epic nello spazio del team (lo spazio si crea se manca), figlio del work package, con l'assegnazione al team.
  - Un work package nato da un impatto usa l'epic dell'impatto.
  - A mano: `POST /plan-items/{id}/epic`. L'avanzamento sono le story chiuse degli epic (`work.ProgressOf`, `work.EpicsOfWorkPackage`).
- **A cascata:** attività con avanzamento dichiarato, `POST /plan-items/{id}/progress {percent, note, date?}`, storicizzato in `ext_plan_progress`. Lo storico si legge con `GET`.
  - L'avanzamento del work package è la media delle attività pesata sulle stime.
  - Le ore si registrano sull'attività (e sul work package) dal blocco «Ore lavorate» della colonna laterale (`WorkSections.tsx`), in `work_logs`. Registra l'assegnatario o chi ha `element.write`: lo spazio PRJ non ha un team.
- **Fornitore (passo 4):** `delivery_mode = supplier`, il fornitore del catalogo (`supplier_id`, tipo `ict_provider`), contratto, contatto del fornitore, SAL e deliverable: vedi «Fornitori» sotto.

**Import dal timesheet aziendale:** i profili CSV dei costi (`import_profiles`, target `cost_entries`) riconoscono l'elemento per chiave, quindi anche un'attività (`ATT-12`); lo verifica il test.
- Le ore come `work_logs` non hanno ancora un target di import: il vincolo di `import_profiles.target` prevede `work_logs`, ma `finance/internal/importcosts` gestisce solo `cost_entries`.
- L'import di progetti (`importer`) scrive ore solo sugli elementi che crea, epic, story, task e bug in uno spazio di team.
- Il passo minimo è un target `work_logs` nei profili CSV, con la colonna «elemento» per chiave, come per i costi.

## Numeri del progetto

`projects.Numbers` (e `computeNumbers` sul piano già caricato) è l'unica funzione dei numeri. La usano la Panoramica (`GET /projects/{ref}/overview`), l'elenco (`GET /projects`) e i fatti del tipo `project` (`avanzamento`, `open_work_packages`, `late_milestones`).

- **Avanzamento:** work package del fornitore: ultimo SAL accettato (percentuale complessiva, oppure importi accettati fin lì sul valore del contratto, al massimo 100), poi i deliverable accettati sul totale, poi la percentuale dichiarata (`progress_source` `claims` | `deliverables` | `declared`). Progetto: media dei work package non annullati, pesata sul peso manuale o, senza, sulla stima in giorni. Un work package senza stima pesa la media delle stime degli altri. Con `progress_method = equal` pesano tutti uguale. Una voce chiusa vale 100.
- **Date:** previsione (inviluppo), baseline in vigore, effettive (primo avvio, ultima chiusura).
- **Baseline:** scostamento della fine in giorni lavorativi (`variance_days`) e in percentuale della durata di baseline (`variance_pct`); milestone oltre la tolleranza (`over_tolerance`), fine oltre la tolleranza (`end_over_tolerance`); scostamento del costo (forecast, altrimenti approvato) rispetto alla baseline (`budget_variance_pct`), solo a chi vede il budget.
- **Milestone e ritardi:** prossima milestone; work package e milestone in ritardo, in giorni lavorativi.
- **Dipendenze bloccate:** `waiting` se la voce doveva partire e il predecessore non è chiuso, `violated` se le date non rispettano la dipendenza.
- **Fornitori e componenti condivisi:** SAL da accettare (`claims_pending`), conflitti con altri progetti (`conflicts`, con i limiti di visibilità del piano).
- **Altro:** change request da inviare o in approvazione (figlie del progetto), rischi collegati al progetto o alle sue richieste, ruoli obbligatori mancanti, margine sulla scadenza normativa (o desiderata) delle richieste.
- **Budget (passo 5):** il budget del progetto, vedi «Budget del progetto» sotto.
- **Perimetro (passo 5):** work package e milestone nati dopo la baseline in vigore (`scope_added`) e quelli della baseline poi annullati o tolti dal piano (`scope_removed`). Le attività no: sono il dettaglio di un work package a cascata.
- **Semaforo:** rosso con una milestone in ritardo, la previsione oltre la scadenza o uno scostamento oltre le tolleranze (date o budget); giallo con work package in ritardo, dipendenze bloccate, dipendenze da milestone di altri progetti in ritardo (`external_late`, passo 6), conflitti con altri progetti, perimetro cambiato (`scope_changed`), ruoli mancanti o un piano che costa più del budget approvato (`plan_over_budget`, solo a chi vede il budget).

## Cancelli di fase

- Il cancello si accende per fase (`PATCH /plan-phases/{id} {gate_enabled}`); è acceso di default nel modello a cascata.
- Con un cancello acceso e non approvato, le voci delle fasi successive non passano a una fase `in_progress` o `done`: errore `validation.projects.gate_closed`, dal gancio sui passaggi.
- `POST /plan-phases/{id}/gate` apre l'approvazione (soggetto `phase_gate`, politica «Cancello di fase»). L'esito torna con `OnClose`: approvato apre le fasi successive, respinto le blocca, rimandato torna da chiedere.

### Cancelli senza firma

Una regola di «Cancello di fase» può non chiedere firme ([`Rule.automatic`](who-approves.md)). Allora il cancello si apre da solo (`gates/automatic_gates.go`), in ordine di fase, quando i cancelli prima sono approvati e non manca nessuno dei documenti richiesti fino a quella fase. I documenti contano anche se il piano documentale è impostato per avvisare soltanto.

- **Un cancello risponde anche delle fasi prima** che non ne hanno uno: contano i documenti richiesti dall'ultimo cancello acceso in poi.
- **Senza nessun documento** da controllare la fase si apre quando il suo lavoro è concluso. Se non ha nemmeno del lavoro non si apre da sola, altrimenti un progetto appena creato avrebbe già i cancelli aperti: la fa passare chi pianifica.
- **Quando si controlla.** `OpenReadyGates` parte dall'approvazione o dal completamento di un documento, dal ricalcolo del piano documentale, dalla fine del lavoro di una fase, dalla modifica delle fasi e dall'esito di un altro cancello. `RunAutomaticGates` ripassa tutti i progetti aperti ogni `REGIA_APPROVAL_INTERVAL` e riprende quelli già in corso quando cambia la regola.
- **Controlla ora.** È la stessa `POST /plan-phases/{id}/gate`: apre il cancello se non manca niente, altrimenti risponde `gate_docs_missing` o `gate_work_open`. La deroga è rifiutata (`gate_automatic_waiver`) perché nessuno potrebbe firmarla.
- **Un cancello respinto** prima del cambio della regola non si apre da solo: serve «Controlla ora». Una richiesta di firma già aperta si chiude con la firma.
- **Traccia.** Attività `gate_opened` senza autore (con autore se lo ha aperto «Controlla ora» su una fase vuota), riga di registro `plan.gate.open`, avviso ai project manager. Nel piano la fase porta `gate_opened_alone` oppure, se è chiusa, `auto_gate` con ciò che aspetta.

### Origine della fase e decisione

In `internal/modules/projects/plan/phases.go`, `gate_from_model` distingue le protezioni previste dal modello. Per disattivarne una passa anche `reason`, incluso quando opera Admin. Se la firma è in corso, la disattivazione annulla la richiesta pendente, registra `gate_cancelled` e riporta il cancello a `open`. Alla prima rinomina `gate_context` conserva il nome originario usato da `plan_phase`.

Per distinguere una fase ancora da autorizzare da una carenza di firmatari, confronta lo stato del cancello con il percorso risolto e le esclusioni del [motore di approvazione](who-approves.md). Ripeti la verifica con un’assegnazione sull’epic collegato al work package e con la sola appartenenza al team. Solo la prima costituisce di per sé un contributo. La [guida al piano](../guide/04-projects.md) mostra dove leggere il dettaglio.

## Baseline e change request (passo 3)

- **Baseline:** `POST /projects/{ref}/baselines {note}` fissa la prima (chi pianifica il progetto); con una baseline già presente risponde `validation.projects.baseline_exists`. Le successive nascono da una change request approvata o dalla firma di un nuovo budget (`from_budget`: stesso piano, soldi nuovi). `GET /projects/{ref}/baselines` le elenca, `GET /plan-baselines/{id}` ne dà le voci.
  - Immutabili: un trigger (`plan_baseline_immutable`) rifiuta `update` e `delete` diretti; passano solo quelli a cascata da un vincolo (cancellazione del tenant o degli elementi, copia dell'ambiente di prova).
  - Il piano (`GET /projects/{ref}/plan`) porta `baseline` (in vigore), `tolerance` e, per voce, `in_baseline`, `baseline_start`, `baseline_end`, `variance_days`. Il Gantt le disegna in trasparenza sotto le barre.
- **Tolleranze:** del tenant in `project_settings` (Configurazione → Progetti; predefinite +10 giorni lavorativi, +5% sul budget), sovrascrivibili per progetto in `ext_project` (passo 5: `PUT /projects/{ref}/tolerance {days, budget_pct}`, `null` torna a quella del tenant, dalla scheda «Piano»). Le tolleranze del progetto le cambiano l'amministratore, il governo del portafoglio (`portfolio.admin`) e chi ha sul progetto il ruolo `pmo` o `sponsor`, non il PM: il piano porta `project_tolerance` e `can_edit_tolerance`. Dopo il salvataggio si ricontrolla il piano.
- **Change request automatica:** se c'è una baseline e nessuna change request aperta, nasce un elemento `change_request` figlio del progetto con il piano proposto (la fotografia del piano) e gli scostamenti quando:
  - una milestone non chiusa o la fine del progetto vanno oltre la tolleranza in giorni, dopo ogni spostamento salvato (`saveChanges`: trascinamento, cascata, pianificazione automatica);
  - (passo 5) il costo del progetto (previsione, altrimenti approvato) supera la tolleranza sul budget della baseline: il controllo parte da `finance.Service.Changed`, chiamata quando si approva una versione di budget, si pubblica una previsione o si approva un trasferimento, sul progetto o su una sua richiesta (`projects.BudgetChanged`). Prima la baseline prende il budget approvato (`plan.RebaseBudget`), quindi un aumento già firmato non apre niente; la change request automatica la apre il sistema, e la può firmare anche chi ha provocato lo scostamento. Scostamento `budget` con `pct`;
  - (passo 5) si aggiunge o si toglie un work package o una milestone rispetto alla baseline: creazione, cancellazione, passaggio a una fase annullata. Scostamenti `scope_added` e `scope_removed`;
  - (passo 5) si salvano tolleranze del progetto più strette.
  - Il titolo dice cosa è uscito: «Scostamento oltre le tolleranze», «Budget oltre la tolleranza», «Variazione del perimetro».
- **A mano:** `POST /projects/{ref}/change-requests {title?, reason}`; una sola aperta per progetto (`validation.projects.cr_open`).
- **Approvazione:** come il cancello di fase, nel motore delle approvazioni (soggetto `change_request` sul progetto, politica «Change request»). Se non parte (nessuna politica, manca lo sponsor), la change request resta «Da inviare» con codice e messaggio in `blocked`, e lo spostamento va comunque a buon fine. `POST /change-requests/{id}/submit {reason?}` la invia, `POST /change-requests/{id}/withdraw` la ritira: da inviare oppure (passo 5) in approvazione. In approvazione si annulla anche la richiesta nel motore delle approvazioni (`cancelled`, passi `skipped`), che sparisce dalla posta di chi doveva decidere; la baseline resta. La change request porta `can_withdraw`. Errore `validation.projects.cr_withdraw` se non è più ritirabile.
  - Esito con `OnClose`: approvata, il piano proposto diventa la baseline successiva (e si ricontrolla il piano attuale, che può essersi mosso intanto); respinta, la baseline resta; rimandata, torna da inviare.
  - Le fasi del processo di partenza (`change_request_standard.json`: Da inviare, In approvazione, Approvata, Respinta, Ritirata) le muove il modulo; a mano si può solo ritirare.
- **Con i soldi:** se l'importo chiesto è diverso da quello in vigore (`core.Money.InForce`, tutti gli anni), la change request non apre una sua approvazione: `submitMoney` chiede una nuova versione del budget e `approval_request_id` è quello del budget. L'esito arriva da `MoneySent`, `MoneyBack` e `MoneyDecided` (`change/money.go`). `projects` conosce solo l'interfaccia `core.Money`; l'adattatore verso `finance/asks` è in `internal/api/projects/change_money.go`.
- **Visibilità:** baseline e change request seguono quella del singolo elemento come il piano: le voci che l'attore non legge arrivano senza titolo, le change request che non legge non compaiono, il budget della baseline compare solo a chi vede quello del progetto.

## Fornitori (passo 4)

- **Chi fa cosa** (decisione 3 del 2026-11-26: il fornitore entra come utente esterno oppure no, per work package):
  - chi pianifica il progetto imposta contratto, contatto (`supplier_contact` sul work package) e `supplier_updates`, crea i deliverable, accetta o respinge SAL e consegne;
  - con `supplier_updates` acceso il contatto dichiara i SAL e consegna i deliverable; spento, lo fa il PM, che può anche inserire e accettare insieme un SAL ricevuto fuori da Regia (`accept: true`).
  - Il contatto del fornitore può essere un membro senza permessi sul tenant: legge il work package come stakeholder, e il ruolo passa ai SAL e ai deliverable del work package (`shareContacts`), quindi vede solo quelli. Aggiorna date e stima del suo work package come il referente del team (`canUpdateItem`).
- **SAL:** percentuale complessiva (non scende sotto l'ultima accettata) e/o importo del periodo; uno solo da accettare alla volta. Respingere chiede il motivo. Il SAL accettato entra nello storico dell'avanzamento del work package (`ext_plan_progress`, nota «SAL n»). Il processo di partenza (`progress_claim_standard.json`: Dichiarato, Accettato, Respinto, Ritirato) lo muove il modulo; a mano si ritira solo un SAL dichiarato.
- **Deliverable:** da consegnare → consegnato → accettato, oppure respinto (torna da consegnare, con il motivo). Processo `deliverable_standard.json`; a mano solo «Annulla».
- **Importi** (contratto, SAL, totale accettato): solo a chi pianifica il progetto e al contatto del fornitore.
- **Avvisi:** SAL dichiarato e deliverable consegnato arrivano ai PM del progetto (notifica `project`, eventi `claim_submitted`, `deliverable_delivered`).

| API | cosa |
| --- | --- |
| `GET /plan-items/{id}/supplier` | contratto, contatti, SAL, deliverable, avanzamento, permessi (`can_edit`, `can_declare`, `amounts_visible`) |
| `PUT /plan-items/{id}/supplier` | `supplier_updates`, `contract_ref`, `contract_amount_cents` (o `clear_amount`), `contract_currency`, `contact_id` ("" lo toglie) |
| `POST /plan-items/{id}/claims` | nuovo SAL `{percent?, amount_cents?, period_end?, note?, accept?}` |
| `POST /progress-claims/{id}/decision` | `{outcome: accepted \| rejected, note}` |
| `POST /plan-items/{id}/deliverables` | nuovo deliverable `{title, due?, milestone_id?}` |
| `POST /deliverables/{id}/deliver`, `POST /deliverables/{id}/decision` | consegna e decisione |

## Componenti condivisi (passo 4)

- **Conflitto:** due work package aperti con date, di progetti diversi e aperti, sulla stessa applicazione e con periodi sovrapposti (`conflictsSQL`). Il piano li porta sul work package (`conflicts`), la Panoramica nei numeri; l'altro progetto non leggibile diventa «un altro progetto».
- **Avviso al team owner:** dopo ogni spostamento salvato, la creazione di un work package e il cambio di applicazione (`notifyConflicts`), il referente e i membri del team owner dell'applicazione (`ext_application.owner_team_id`) ricevono una notifica `project` (evento `conflict`) sull'applicazione, una volta per coppia (`plan_conflicts`). Il payload porta le chiavi dei progetti, non i titoli. Quando il conflitto si risolve la coppia si dimentica.

## Programmi (passo 4)

- Il programma è un elemento `program` dello spazio PRJ; i progetti lo citano in `ext_project.program_id`. Lo crea chi scrive gli elementi (ne diventa `program_manager`); un progetto entra o esce dal programma con `PUT /projects/{ref}/program {program}` (chi pianifica il progetto o governa il programma).
- **Numeri:** `computeNumbers` sulle voci di tutti i progetti leggibili messe in un solo piano, con il metodo e le tolleranze del tenant; il semaforo è il peggiore tra quello aggregato e quelli dei progetti (che contano anche baseline e budget); il budget è la somma di quelli dei progetti nella stessa valuta.
- **Roadmap:** per progetto date previste e di baseline, scostamento, milestone con data di baseline, contrattuale e ritardo.

| API | cosa |
| --- | --- |
| `GET /programs`, `POST /programs` | elenco con i numeri, nuovo programma `{title, body_text?}` |
| `GET /programs/{ref}` | numeri aggregati, progetti con numeri e milestone, `can_edit` |
| `PUT /projects/{ref}/program` | mette il progetto nel programma (`""` lo toglie) |

## Budget del progetto (passo 5)

- Il budget del progetto è costruito sulla finanza: i budget con `element_id` del progetto (si scrivono nella Panoramica del progetto o in Finanza) più quelli delle richieste di cui porta il budget (`carries_request_scope`); consuntivo e impegnato vengono da `cost_rollups` sull'unione delle famiglie (`finance_family`) di progetto e richieste, contati una volta sola. Lo calcola `finance.ProjectTotals`, che il server passa al modulo come `BudgetFunc(ctx, tx, actor, projectID, requestIDs)`.
- `Numbers.budget`: previsto (`approved_cents`), in approvazione (`pending_cents`), impegnato, speso, previsione a finire, consumo, e l'elenco delle versioni in vigore (`budgets`, con la chiave dell'elemento). `budget_visible` dice se l'attore vede il budget anche quando non c'è ancora.
- **Chi lo vede:** `finance.read`, chi pianifica il progetto, chi ha sul progetto un ruolo tra sponsor, business owner, PMO, program manager e responsabile operations, il program manager o lo sponsor del programma, chi legge una delle richieste di cui il progetto porta il budget. Il team e il contatto del fornitore no.
- **Panoramica:** blocco «Budget e costi» (`ProjectBudget`) con stima, approvato, ordinato, speso e resta, uguali a quelli della richiesta: li calcola lo stesso codice (`totals.go`, sull'unione degli elementi del lavoro). Il budget si scrive nella richiesta; qui solo se il progetto non ne ha una.
- **Programma:** il budget di ogni progetto nella tabella (`ProgramProject.budget`, solo a chi lo vede) e la somma nei numeri del programma, come prima.
- La baseline fotografa il budget del progetto così calcolato (prima solo quello delle richieste).

## Status report del progetto (passo 5)

- È lo status report della richiesta (`status_reports`, `internal/modules/report`): bozza, invio, presa visione, confronto, export. La fotografia (`data`) per il progetto viene dai numeri del progetto: il server collega `report.ProjectSnapshot` a `projects.Numbers` (`projectStatusSnapshot` in `internal/api/projects/projects.go`), con gli occhi dell'autore. `data.project` porta semaforo e motivi, avanzamento, work package e milestone, baseline e scostamenti, perimetro, ritardi, voci oltre la tolleranza, bloccate, SAL da accettare, conflitti, change request aperte, rischi e ruoli mancanti; `schedule.planned_pct` è l'avanzamento atteso (`projects.PlannedPct`).
- **Semafori proposti** (`suggestProject`): tempi da milestone in ritardo, scadenza superata, tolleranze e avanzamento contro atteso; costi dalla tolleranza sul budget e poi dalle regole della richiesta; perimetro dalle voci aggiunte o tolte e dalle change request in corso; rischi da rischi aperti, conflitti e ruoli mancanti. Sintesi, fatte, prossime, rischi e decisioni sono precompilati (`prefillProjectText`); il PM corregge e commenta.
- **Chi:** scrivono il PM, il PMO e chi ha `element.write`; prendono visione sponsor e PMO; all'invio avvisa chi segue il progetto (gli stakeholder, quindi lo sponsor), notifica `report` evento `submitted`.
- **Visibilità alla lettura** (`redactProject`): le voci che chi legge non può leggere arrivano senza titolo; chi non vede il budget del progetto riceve `cost.hidden` senza importi.
- **API:** `GET|POST /projects/{ref}/status-reports`, `GET .../prefill`, `PUT .../schedule`, e il singolo report su `/project-reports/{id}` (`PATCH`, `DELETE`, `/refresh`, `/submit`, `/acknowledge`, `/compare`, `/export.md`), prefisso del modulo dei progetti: funziona anche con la domanda spenta. Gli stessi handler della richiesta.
- **Promemoria:** il report è atteso per i progetti in una fase `in_progress`; le richieste confluite in un progetto non lo chiedono più (lo chiede il progetto).
- **Interfaccia:** scheda «Stato» del progetto (`StatusReportsTab kind="project"`), con i numeri del progetto nel blocco dei dati; in Panoramica il blocco «Status report» con gli ultimi tre inviati, la bozza in corso e la prossima scadenza.

## «In arrivo dai progetti» (passo 5)

- `GET /projects/incoming?team=<id>|space=<chiave>&weeks=8` (da 1 a 52): work package con quel team e attività di quei work package, aperti, di progetti aperti, con date che toccano le prossime settimane. Il work package nella fase iniziale è `proposed` (da accettare); quello agile accettato porta i suoi epic. Le voci che l'attore non legge non compaiono e si contano in `restricted`; il progetto e il work package non leggibili restano senza titolo.
- **Interfaccia:** nel backlog del team (colonna a destra), con la finestra di 4, 8 o 12 settimane, se il modulo dei progetti è acceso e lo spazio è di un team.

## Riepilogo sulla richiesta (passo 6)

- `GET /demand/requests/{ref}/status-reports` di una richiesta confluita porta `project`: chiave, titolo, l'ultimo report inviato del progetto (`latest`, con i limiti di chi legge come gli altri report del progetto) e quanti ne ha (`submitted`). Chi non legge il progetto riceve solo `restricted`. La periodicità della richiesta non è più attesa né in ritardo.
- Nuovi report della richiesta non si creano più: `validation.report.status_in_project`. Quelli vecchi (e una bozza già aperta) restano.
- **Interfaccia:** in cima alla scheda «Stato» il blocco «Status report del progetto» (`data-testid="stato-progetto"`) con l'ultimo report (semafori, sintesi, presa visione) e il link alla scheda «Stato» del progetto; sotto, «Report della richiesta, prima del progetto».

## Applicazione e progetti nel tempo (passo 6)

- `GET /projects/by-application?app=<chiave|id>`: i work package (non annullati, di progetti non annullati) sull'applicazione, con progetto, fase, team, modo, date, stato e `open`; i conflitti (`conflicts`: coppie di work package aperti, con date, di progetti diversi, con il periodo sovrapposto), la stessa regola di `conflictsSQL`. Un progetto non leggibile lascia la voce senza progetto, titolo, fase e team; un work package non leggibile senza titolo e team. Serve leggere l'applicazione.
- **Interfaccia:** scheda «Progetti» dell'applicazione (se il modulo dei progetti è acceso): conflitti in testa, poi i work package nel tempo su un asse a mesi; sul telefono un elenco.

## Dipendenze tra progetti (passo 6)

- **Modello:** `project_dependencies`. La data che serve è `need_by` oppure, senza, l'inizio della voce che dipende (una delle due è obbligatoria: `validation.projects.xdep_need`). La dipendenza è in ritardo (`late_days`, giorni lavorativi) se la milestone non è raggiunta e la sua data prevista, o oggi se è già passata, va oltre la data che serve.
- **API:** `POST /projects/{ref}/dependencies {milestone_id, item_id?, need_by?, note?}` (chi pianifica il progetto, e deve leggere la milestone; non del progetto stesso, `xdep_same`; voce del progetto, `xdep_item`; senza doppioni, `xdep_exists`), `DELETE /projects/{ref}/dependencies/{id}`, `GET /projects/{ref}/dependency-candidates` (milestone aperte di altri progetti aperti che l'attore legge, prima quelle dello stesso programma). Le prime due restituiscono il piano.
- **Piano:** `external` (le dipendenze del progetto da altri) e `dependents` (gli altri progetti che aspettano le sue milestone), con i limiti di visibilità (`limitDeps`): l'altro progetto non leggibile lascia la dipendenza `restricted`, senza progetto né milestone; restano le date.
- **Numeri:** `external_late` e il motivo `external_late`, giallo. Nella mappa dei semafori contano per i tempi.
- **Avviso:** `notifyDeps` dopo ogni spostamento salvato (`saveChanges`, del progetto della milestone o di quello che dipende) e alla creazione: ai PM del progetto che dipende, notifica `project` evento `dependency_late` con le chiavi e le date, una volta per data della milestone (`alerted_end`); quando la dipendenza rientra l'avviso si dimentica.
- **Interfaccia:** nel piano il riquadro «Dipendenze da altri progetti» (aggiungi, togli, in ritardo, chi aspetta le milestone di questo) e il segno ⇠ sulla riga della voce; in Panoramica tra le dipendenze bloccate; nella roadmap del programma il segno ⇠ alla data che serve, rosso se in ritardo, e la riga nell'elenco del telefono.

## Mappa dei semafori e roadmap di portafoglio (passo 6)

- `GET /projects/portfolio?closed=true|false`: i progetti leggibili (`element.read`, come l'elenco) con la riga della roadmap (`ProgramProject`, con le dipendenze), il programma, il modello e i semafori per ambito (`signalsOf`):

| ambito | rosso | giallo | altro |
| --- | --- | --- | --- |
| tempi | milestone in ritardo, oltre la scadenza, oltre le tolleranze | work package in ritardo, dipendenze bloccate, dipendenze da altri progetti in ritardo | `none` senza piano |
| budget | oltre la tolleranza | previsione o speso più impegnato oltre l'approvato | `none` senza budget, `hidden` per chi non lo vede |
| perimetro | — | perimetro cambiato o change request aperta | `none` senza baseline |
| rischi | — | rischi aperti o ruoli obbligatori mancanti | |
| conflitti | — | conflitti con altri progetti | |

- **Interfaccia:** scheda «Semafori» nella pagina dei progetti (`PortfolioMap.tsx`): ricerca, programma, semaforo generale, ambito con problemi, raggruppamento per programma, anche i chiusi; sul telefono un elenco.
- **Roadmap di portafoglio (§4):** la pagina Roadmap, con il modulo dei progetti acceso, mostra prima i progetti (la roadmap del programma, con milestone, baseline e dipendenze) e poi le richieste non ancora confluite in un progetto (`RequestWindow.in_project`). La cabina di portafoglio resta sulle richieste.

## Governo dei progetti

La pagina `/projects/oversight` e il pacchetto `internal/modules/projects/oversight`. Guida per chi la usa: [Governo dei progetti](../projects-oversight.md).

- **Niente copie dei dati.** Stati, attese e passi si calcolano a ogni lettura dal processo del progetto, dalle valutazioni, dalle approvazioni e dal piano. Le fasi si prendono nell'ordine del processo, mai per nome. Restano scritti soltanto il punto (`project_oversight_points`: lo stato di ogni progetto in un momento) e le riletture (`project_oversight_reads`).
- **Passi.** Per ogni fase attraversata: i controlli della freccia presa, le valutazioni obbligatorie, le approvazioni, i giorni nella fase. Un controllo che guarda solo le valutazioni non è un passo suo: parlano già loro. Un passaggio forzato salva nella storia i controlli che erano aperti (`gates_open`), così un nome cambiato dopo non perde il passo saltato.
- **Ritardi.** In giorni lavorativi del calendario dell'organizzazione. La pausa per un chiarimento sposta la scadenza e si somma in `ext_review.paused_days`, così i tempi dei team non la contano.
- **Nomi.** `people` è valorizzato solo se la voce è in ritardo. I tempi (`GET /projects/oversight/times`) non contengono persone.
- **Permessi.** Legge chi ha `projects.plan` o `audit.read`; sollecita e segna le riletture chi ha `projects.plan`; il punto riguarda tutta l'organizzazione e chiede `projects.plan` su tutta l'organizzazione. I progetti riservati e gli spazi nascosti restano fuori dai conti.
- **API:** `GET /projects/oversight`, `GET /projects/oversight/times`, `GET /projects/{ref}/followed-path`, `POST /projects/oversight/{point|read|remind}`.
- **Interfaccia:** `web/src/pages/oversight/`; il server manda codici e numeri, le frasi si compongono in `words.ts`.

## Contratto del fornitore dal registro ICT (passo 6)

- `PUT /plan-items/{id}/supplier {contract_id}` collega il work package a un contratto di `ict_contracts` (`""` lo scollega). Il contratto deve essere del fornitore del work package (`validation.projects.contract_supplier`); senza fornitore il work package prende quello del contratto. Serve leggere il fornitore.
- `GET /plan-items/{id}/contracts`: i contratti collegabili (del fornitore, o di tutti i fornitori leggibili se non c'è), per chi pianifica.
- **Valori:** `contract.ref`, `amount_cents` e `currency` valgono quelli scritti sul work package e, dove mancano, quelli del contratto (riferimento, costo annuo, valuta); `own_ref` e `own_amount_cents` sono quelli scritti; `linked` è il contratto con fornitore, date, costo annuo (agli stessi che vedono gli importi) e scadenza. I SAL a importo si misurano sul valore che vale (`contractAmountSQL`). Collegare non tocca i dati già scritti.
- **Interfaccia:** nel pannello del fornitore «Contratto dal registro ICT» (scelta e «Collega») o il contratto collegato con «Scollega»; riferimento e importo del contratto collegato fanno da segnaposto ai campi del work package.

## Piano documentale, modelli di piano e variante di processo (ondata 2)

- **Dati** (migrazioni 0311 e 0312, tutte con `tenant_id` e RLS): `document_plan_rows` (chiave, nome, condizione, fase, ruolo o gruppo dell'autore, ruolo del revisore, ruolo o gruppo dell'approvatore, modello di pagina, fonte, ordine, archiviata), `document_plan_settings` (spazio dei documenti e `gate_mode` block|warn), `plan_templates` (chiave, nome, fasi `[{name, gate, build, when}]`, archiviato). `ext_deliverable` ha `work_package_id` facoltativo e le colonne dei documenti interni (`internal`, `kb_page_id`, `plan_row_key`, `plan_phase_id`, autore, `no_longer_required`, `completed_version`); un vincolo lega interno, pagina e riga.
- **Fasi secondo i dati del progetto** (migrazione 0369, `conditional_stages.go`): una fase del modello può avere la condizione `when` (per esempio `project_size: Grande`), nello stesso linguaggio del piano documentale. Il progetto nasce con tutte le fasi; quando un dato della condizione cambia, quelle che non servono escono e poi rientrano (`ext_project.skipped_phases` ricorda quali). Una fase non esce se il progetto è già partito, se un cancello è già stato chiesto o se dentro c'è lavoro, una milestone o un documento richiesto. Modificare il modello non tocca i progetti che ci sono.
- **Scelte che cambiano altro** (`engine/edit_effects.go`): con `ask` la modifica di un campo che sposta il processo o la fase, chiude valutazioni, fa cadere documenti o toglie fasi non si salva e risponde 409 `element.confirm_change` con gli effetti; la scheda li mostra e chiede conferma.
- **Modulo** `internal/modules/docplan`: fatti `required_documents` e `unapproved_required_documents` sul progetto; la sincronizzazione parte da `OnFieldsChanged` solo se un campo cambiato è citato da una condizione, da `OnTransition`, alla creazione del progetto (`projects.Service.AfterCreate`) e dal ricalcolo manuale. `GateItems` e `projects.Service.DocsGate` fanno aspettare il cancello. Il deliverable interno non passa dalle API dei fornitori (`validation.projects.deliverable_internal`).
- **Approvatore facoltativo:** senza approvatore la pagina non è controllata (`RelaxControl`); `POST /deliverables/{id}/complete` (autore o chi pianifica; pagina con versione 2 o più) porta il deliverable ad «accettato» e salva `completed_version`. Con l'approvatore, lo stato segue la pagina controllata (`onTransition`); una versione approvata in vigore mantiene il deliverable accettato anche se la pagina torna in bozza.
- **Variante di processo** (`engine/variant.go`): `variantOnChange` si registra in `engine.New()` su `OnFieldsChanged`; agisce solo se un campo cambiato è citato da un `applies_when` dei processi del tipo, sceglie il primo per priorità che corrisponde e sposta l'elemento (non concluso) con le regole della guida; storia `process`/`variant` o `variant_blocked` (con `VariantNoticeOf` per l'avviso), audit `process.variant`.
- **API:** `GET|PUT /projects/document-plan`, `GET /projects/document-plan/export`, `POST /projects/document-plan/import`, `GET /projects/document-plan/pages/{key}/print`, `GET /projects/{ref}/document-plan`, `POST /projects/{ref}/document-plan/recalc`, `GET /projects/{ref}/document-plan/dossier`, `POST /deliverables/{id}/complete`, `GET /plan-templates`, `PUT /plan-templates/{key}` (i modelli di sistema non si cambiano: `validation.projects.template_system`).
- **Interfaccia:** `pages/projects/DocumentPlanConfig.tsx`, `PlanModelsConfig.tsx`, `DocumentPlanTab.tsx` (montata in `ProjectDocuments.tsx`), `Dossier.tsx` (fascicolo e stampa del singolo documento, con `#print-root` e `print.css`).
- **Prove:** `TestPianoDocumentale` (itest) e `e2e/projects/docplan.spec.ts`.
- **Autore dal portale** (esito dell'ondata 6 §5; `docplan/author_change.go`, `internal/api/report/portal_documents.go`): l'autore del deliverable interno (`author_member_id`, o un membro di `author_group_id`) scrive la sola pagina legata, anche senza leggere lo spazio. Il diritto viene dal dato, come la firma dell'UAT dal passo: `authorDoc` lo verifica (o `engine.ActsAsAdmin`), poi il modulo agisce con `sysActor` tenendo il membro come autore di versioni, attività e audit. API: `GET /portal/documents` (documenti richiesti di cui si è autori), `GET|PUT /portal/documents/{ref}`, `POST|DELETE /portal/documents/{ref}/lock`, `POST /portal/documents/{ref}/review` (`validation.docplan.author_no_version`, `author_blocked`, `author_not_draft`, `author_no_review`), `POST /portal/documents/{ref}/complete`. Chi non è autore riceve 404. Il titolo resta quello del piano. Interfaccia: `pages/portal/PortalDocuments.tsx` («Documenti da scrivere» nella casa del portale, `/portal/documents/$key` con `BlockEditor` in modo `plain`); il guscio del portale e `KnowledgePage` portano `/documents/<chiave>` al portale se si è autori. Prove: `TestAutoreDalPortale` (itest) e `e2e/demand/portal-documents.spec.ts`.

## Ancora aperto

- **Costo annuo come valore del contratto:** collegato a un contratto senza importo proprio, il work package misura i SAL a importo sul costo annuo del registro; per una commessa pluriennale va scritto l'importo sul work package.
- **Dipendenze e baseline:** la dipendenza da un altro progetto non entra nella baseline né apre change request; segnala e basta.

## Nota sulla visibilità

Il piano, la baseline, le change request, i conflitti, il programma, le dipendenze tra progetti, la scheda dell'applicazione e la mappa dei semafori applicano i limiti del singolo elemento (`visibility.go`): una voce non leggibile resta con date, avanzamento e dipendenze ma senza titolo, persone e collegamenti. Il fornitore esterno vede il suo work package, i suoi SAL e i suoi deliverable perché ne è stakeholder.
