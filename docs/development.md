# Sviluppo

Per orientarsi nel codice parti da [Architettura del codice](architecture.md) e dalle regole in [AGENTS.md](../AGENTS.md). Chi arriva per la prima volta trova in [Primo giorno](onboarding.md) due richieste seguite dal browser al database e i passi per aggiungere un campo; ogni modulo ha un `README.md` nella sua cartella.

## Requisiti
- Go (la versione è in `go.mod`; il toolchain si scarica da solo)
- Node 24 e pnpm (versione in `web/package.json`)
- Binari di Postgres ≥ 16 nel PATH, oppure `REGIA_PG_BIN`. Il pacchetto usa la 18, con pgvector.

## Primo avvio
```bash
make web     # compila il frontend dentro internal/webui/dist/app
make build-dev   # binario di sviluppo in bin/regia-dev (con il tag devtools: finti connettori, AI finta, comandi dev e bench)
make seed        # tenant "demo" e "altro" + persone del demand (credenziali in scripts/dev-seed.sh)
make run         # http://127.0.0.1:8080
# make build produce invece il binario di produzione in bin/regia, senza gli strumenti di sviluppo
```
Persone di prova nel tenant demo: `admin@`, `richiedente@` (solo portale), `dm@` (demand manager), `sponsor@`, `pmo@`, `lead@`, `arch@`, gli sviluppatori `dev@` e `dev2@` e i valutatori `sicurezza@`, `architetture@`, `dpo@`, `compliance@demo.test`, per rischi e incidenti `rischi@`, `rischi2@`, `incidenti@demo.test`, e per gli altri ruoli operativi `conformita@` (compliance officer), `revisore@` (auditor), `rilasci@` (release manager), `test@` (responsabile dei test), `collaudo@` (tester), `continuita@` (responsabile della continuità), `accessi@` (responsabile degli accessi) e `devsecops@demo.test` (responsabile DevSecOps): ogni azione di «Chi fa cosa» ha almeno una persona.
Richieste di esempio in varie fasi dello stage-gate: `scripts/dev-demo-data.sh http://127.0.0.1:8080` (con il server avviato).

## Argomenti
- [Avvio del frontend](development/bootstrap.md): primo caricamento, sessione, router e come si aggiunge una pagina senza appesantire l'avvio.
- [Interfaccia](development/interface.md): design, temi, schermate, barra della query.
- [Testi e lingue](development/texts-and-languages.md): catalogo dei testi, aree registrate in automatico, nuove lingue, formati, testi del server.
- [Esercizio e dati](development/fiscal-year.md): come gira il binario, variabili d'ambiente, regole sui dati, migrazioni, Docker, comandi di amministrazione.
- [Test e benchmark](development/test.md): suite Go e frontend, e2e Playwright, benchmark.
- [Demand e richieste](development/demand.md): API del demand, processi, impatti, questionari, campi personalizzati, status report.
- [Discovery](development/discovery.md): interviste, Vision e candidati prima del demand, accesso per persona, fonti private, pubblicazione come richiesta o progetto, assistente AI; la logica sta in `internal/api/discovery/`.
- [Valutazione, budget e governo](development/governance.md): graduatoria, governance, budget e costi, sintesi di scheda.
- [Organi, sedute e agenda](development/governance-bodies.md): modulo `governance`, organi collegiali, quorum, sedute, decisioni, verbale, correzioni, ratifica fuori seduta, proposte al comitato, agenda prenotabile.
- [L'area che paga un budget](development/budget-link.md): scelta dell'area nel budget di una richiesta o di un progetto e soldi che le restano.
- [Budget e costi](development/finance.md): modulo `finance`, versioni del budget e catena di approvazione, plafond, costi riservati, ore, valute, earned value, budget gerarchico con periodi, ripartizione e chiusura.
- [Architettura enterprise](development/enterprise-architecture.md): capacità, applicazioni, dipendenze, diagrammi.
- [Accessi e persone](development/access.md): OIDC, token API, MFA, webhook, permessi lungo i gruppi, moduli per tenant.
- [Identità aziendale](development/corporate-identity.md): OIDC completo con i gruppi dell'IdP mappati a mano sui gruppi di Regia, SCIM 2.0, esterni a zero ruoli, nessuna scalata dei permessi ([guida per chi amministra](corporate-identity.md)).
- [Revisione degli accessi](development/access-review.md): scadenze degli accessi, campagne di conferma o revoca su Regia e sulle applicazioni del catalogo, conti importati da CSV o API, evidenza `iam.access_review` ([guida](access-review.md)).
- [Nomi per lingua di fasi e opzioni](development/language-labels.md): `labels` di fasi e opzioni, traduzioni in Campi e nell'editor dei processi.
- [Scorecard e catalogo dei requisiti](development/scorecard-catalog.md): editor visuali, pesi, regole con il costruttore, import CSV delle voci.
- [Processi guidati](development/guided-processes.md): diagramma adattivo, «Aggiungi un passo», priorità, mappa dei processi, rischi e incidenti a righe.
- [Portafoglio (nel codice «cabina»)](development/portfolio-control-room.md): pagina unica del portafoglio; graduatoria, budget dal plafond, capacità e roadmap insieme, scenari, pacchetto della seduta e verbale.
- [Ambiente di prova](development/sandbox.md): tenant di prova collegato, differenze e promozione selettiva.
- [Primo avvio guidato](development/first-setup.md): «Inizia da qui», modelli per tipo di azienda (banca/assicurazione, demand snello), cosa è applicato e ripristino, stati vuoti.
- [Modello «Persona sola / home lab»](development/single-person-model.md): in un passo moduli, tipi Attività/Bug/Idea, flusso a quattro fasi, solo la priorità e una board kanban senza sprint con la chiave scelta.
- [Regole a frase](development/sentence-rules.md): «Quando… solo se… allora…» nell'editor dei processi e «Quando si apre» nelle valutazioni.
- [Automazioni](development/automations.md): regole su cambio di campo, a tempo e periodiche; azioni che impostano campi, notificano, commentano, creano elementi collegati e chiamano webhook; idempotenza e niente cicli ([guida](automations.md)).
- [Catalogo del portale](development/portal-catalog.md): voci di catalogo, editor visivo del modulo, instradamento, richieste simili e una bozza per voce.
- [Visita guidata, termini e «Chi sei per Regia»](development/guided-tour.md): la storia di una richiesta in undici passi, il «?» dei termini, i profili in «Da fare».
- [Percorso della richiesta](development/request-path.md): dove siamo, chi è coinvolto, catena richiesta → impatti → epic → story, cosa succede dopo, «Cosa faccio adesso» e termini spiegati.
- [Coinvolgi un team](development/involve-team.md): procedura guidata che scrive tipo di valutazione, regola (parere e/o impatto) e nuova versione del processo, con anteprima.
- [Configurazione delegata](development/delegated-configuration.md): «Correggi la fase» sulla singola richiesta, pubblicazione che sposta le richieste delle fasi con le uscite cambiate, «Cosa vuoi fare?» e sola lettura nelle Impostazioni, linguaggio dei testi di configurazione.
- [Chi approva](development/who-approves.md): politiche di approvazione modificabili da chi amministra l'area, con soglie, passi, esiti, anteprima «Cosa cambia», versioni e audit con prima e dopo; le approvazioni aperte restano con le regole di prima ([guida](approvals.md)).
- [Sostituti per assenza](development/substitutes.md): deleghe a tempo dal Profilo e dalla scheda della persona, senza sovrapposizioni, catene né cicli; avviso al sostituto e «come sostituto di» nella casella ([guida](approvals.md#sostituti)).
- [Riassegnare un passo fermo](development/reassign-step.md): chi amministra l'iter affida un passo aperto a una persona, con motivazione, storia e audit ([guida](approvals.md#riassegnare-un-passo-fermo)).
- [Responsabili della configurazione](development/config-owners.md): `config_assignments` per area e per oggetto, `CanConfigure` unica nel motore, `can_edit` per oggetto negli elenchi, «Le mie aree» e «Lo gestisce»; permessi separati `requirements.admin` e `devsecops.admin` con le implicazioni di compatibilità in `rbac.Expand` ([guida](config-owners.md)).
- [Chi fa cosa](development/who-does-what.md): registro delle azioni quotidiane per modulo (`rbac.Duties`), copertura dei ruoli per chi amministra, «chi può farlo» per chi non può, code di «Da fare» che senza nessuno vanno all'amministratore ([guida](who-does-what.md)).
- [Quattro occhi](development/four-eyes.md): modifiche sensibili come proposte da approvare da un secondo responsabile, `SubmitOrApply`, elenco delle voci sensibili dell'amministratore, audit «senza seconda approvazione» ([guida](four-eyes.md)).
- [Azioni pronte](development/ready-actions.md): procedure brevi per i responsabili (domanda del questionario, campo obbligatorio, SLA, applicabilità di una norma, passaggio all'indietro) con anteprima eseguita e annullata ([guida](ready-actions.md)).
- [Torna a questa versione](development/restore-version.md): versioni dei processi e di «Chi approva» riportate in bozza o in vigore, «Ripristina questi valori» dal registro con il «prima» dell'audit ([guida](restore-version.md)).
- [Registro leggibile delle modifiche](development/config-log.md): etichette per tutte le azioni, aree, filtro per area, `config-audit` e «Ultime modifiche qui» ([guida](changelog.md)).
- [Calendario aziendale](development/company-calendar.md): chiusure, patrono per sede, settimane diverse, calendari per paese o sede usati da capacità, fogli ore e scadenze ([guida](company-calendar.md)).
- [Avvisi del browser](development/device-alerts.md): coda, invio cifrato, service worker, dispositivi ([guida](device-alerts.md)).
- [Avvisi dell'organizzazione](development/org-notices.md): regole di notifica per processo (fase, creazione, approvazione aperta), obbligatorie in app ([guida](org-notices.md)).
- [Riservatezza della richiesta](development/confidentiality.md): `elements.confidential_root_id`, `element_visibility`, `app.viewer` e `conf_viewer_ok`, filtro nel motore, nelle ricerche, nelle notifiche e nei moduli ([guida](confidentiality.md)).
- [Percorso guidato e mappa dei processi](development/guided-path-map.md): il percorso è confluito in «Inizia da qui»; tappe di configurazione calcolate dai dati del tenant e mappa d'insieme di tipi, fasi, team, valutazioni e approvazioni.
- [Versioni in vigore](development/versions-in-force.md): data di entrata in vigore e di fine, deprecazione, regola di transizione per fase con anteprima, guide allegate; componente riusabile per gli altri moduli.
- [Organizzazioni](development/organizations.md): il superamministratore dell'istanza crea organizzazioni dall'interfaccia e ci entra; comando `regia platform-admin`.
- [Progetti](development/projects.md): progetto sopra le epiche, dalla richiesta approvata o da zero; piano con fasi, work package agili, a cascata o del fornitore, attività, milestone, dipendenze fs/ss/ff; cancelli di fase; avanzamento pesato e Panoramica del PM.
- [Dal demand al progetto](development/demand-to-project.md): modello di avvio `demand_project`, i nove passi di `Apply`, processi di richiesta e progetto, cancelli, ruoli, piano documentale, riapplicazione.
- [Valutazioni sul progetto](development/project-assessments.md): ambiti progetto e work package, `open_review` nei processi del progetto, fatti per i cancelli, modello «Demand snello, valutazioni nel progetto» e `regia tenant apply-model`.
- [Board per team](development/board-team.md): colonne proprie con più fasi, WIP, corsie, modelli Scrum/Kanban/Supporto.
- [Tipi del lavoro](development/work-types.md): board, backlog e «Il mio lavoro» per ogni tipo del modulo work, «Nuovo elemento» con i tipi e i campi della board, tipi di sistema archiviabili senza elementi.
- [Lavoro](development/work.md): pianificazione e tempo, commenti e notifiche, work management, import, viste salvate, «Da fare», etichette nelle liste (`etichetta:`) e board paginata con tutti gli sprint.
- [Collaborazione sugli elementi](development/collaboration.md): commenti con menzioni, allegati su disco per sha256, osservatori e notifiche, permessi, limiti e tipi dei file.
- [Timesheet nel motore delle approvazioni](development/timesheet-approvals.md): settimana inviata come richiesta `timesheet` in «Le mie approvazioni», deleghe, notifiche di invio ed esito.
- [Dossier e requisiti sul progetto](development/project-requirements-dossier.md): risposte dei questionari legate ai dati dichiarati una volta, requisiti su progetto e work package.
- [Requisiti e gate di rilascio](development/requirements.md): requisiti, verifica, deroghe, gate; requisiti veri dalle regole dei questionari (origine `questionnaire`).
- [Requisiti, deroghe e copertura](development/requirements-module.md): modulo `requirements`, stadi e celle, matrice, verifica con firma, deroghe e politica `@exception`, controllo del gate, cataloghi e baseline.
- [Scadenze e classi di deroga](development/deadlines.md): modulo `deadlines`, classi (durata, rinnovi, preavviso), coda unica delle scadenze con sorgenti registrabili, finestra di rinnovo.
- [AI](development/ai.md): impostazioni del tenant, adattatori Anthropic e compatibile OpenAI (cache del prompt e streaming), registro e budget, strumenti con i permessi della persona, assistente, domande sul grafo, server MCP, wiki personale, GRC assistito (collegamenti evidenza → controllo, bozze di policy e runbook, notifica DORA), questionari precompilati con fonte e confidenza, casi di test dalla story, resa delle proposte, regressione per rischio, ragionamento configurabile, fornitore finto ([guida per chi amministra](ai.md), [collegare i client MCP](ai-mcp.md)).
- [DevSecOps](development/devsecops.md): vulnerabilità, connettori GitHub, GitLab, Gitea, ServiceNow, ALM/Quality Center e SonarQube in lettura ([guida Gitea](devsecops-gitea.md), [ServiceNow](devsecops-servicenow.md), [ALM](devsecops-alm.md), [Sonar](devsecops-sonar.md)), gate, politica della pipeline, DORA.
- [Gestione dei test](development/test-management.md): casi di test come elementi con passi versionati, cartelle e copertura di story, epic, bug e requisiti; esecuzioni nelle tabelle generiche dei test, come il connettore ALM; criteri di accettazione e casi proposti dall'AI; regressione per rischio con i file cambiati dei commit ([guida](test-management.md)).
- [Test di sicurezza pianificati](development/security-tests.md): modulo `sectest`, ciclo di vita del test `PT-n`, lista di preparazione, rilievi, verifica in blocco dei requisiti, ripetizione periodica ([guida](security-testing.md)).
- [Commit collegati agli elementi](development/element-commits.md): commit e PR unite di GitHub e Gitea con le chiavi degli spazi (`HL-12`), blocco «Codice» nella scheda, lead time DORA dal primo commit; pagina del rilascio, note di rilascio, «In produzione dal…», chiusura con le parole chiave e certificazione del rilascio ([guida](releases.md)).
- [Change di esercizio](development/change.md): modulo `change`, elemento con processo agganciato all'anagrafica dei rilasci, autorizzazione e sua via, perimetro, finestra e piano, verifiche dopo il rilascio, calendario.
- [Modelli di change standard](development/change-model.md): modulo `changemodel`, condizione, finestra e scadenza, approvazione del CAB, `Check`, proposta di revoca, punti automatici dell'ordine del giorno.
- [Knowledge](development/knowledge.md): documenti della knowledge base.
- [Editor Knowledge a blocchi](development/knowledge-blocks.md): blocchi sopra il Markdown, «/», maniglia, pannello «evidenza di…», nota clean-room.
- [Rischi, conformità e crisi](development/grc.md): rischi, fornitori ICT, incidenti, conformità, vista di crisi.
- [Vista DPO](development/dpo-view.md): registro dei trattamenti, DPIA, violazioni con le 72 ore, flussi di dati.
- [Privacy (codice del modulo)](development/privacy.md): modulo `privacy`, tabelle, rotte, regole di DPIA e violazioni, flussi; rimanda alla [Vista DPO](development/dpo-view.md) per la pagina.
- [Spazio dell'auditor](development/auditor-space.md): incarico, campionamento, richieste di evidenza, rilievi.
- [Controlli vivi](development/living-controls.md): efficacia proposta dal sistema e confermata, evidenze automatiche, rischio ↔ controlli, mappatura guidata.
- [Continuità operativa](development/continuity.md): BIA delle capability, RTO e RPO richiesti e dichiarati, incoerenze sul grafo, piani e test di resilienza ([guida](continuity.md)).

Una funzione nuova si documenta in un file nuovo sotto `docs/development/`; l'indice qui sopra lo aggiorna chi unisce.

## Documentazione dei pacchetti Go

`make docs` genera in `bin/docs/` la documentazione navigabile del codice: apri `bin/docs/index.html` in un browser. L'indice elenca i pacchetti di `cmd`, `internal` e `scripts` raggruppati per strato (comandi, HTTP, moduli, nucleo, piattaforma, strumenti) con la prima frase del commento di pacchetto; ogni pacchetto ha la sua pagina con costanti, variabili, funzioni e tipi (firma, commento e `file:riga`) e gli esempi `Example…` con il risultato atteso. I pacchetti generati da sqlc compaiono solo nell'indice. Lo produce `scripts/godocs` leggendo i sorgenti, senza compilare; in fondo stampa quanti simboli esportati e quanti pacchetti non hanno commento. Il sito la pubblica in `reference/go/`.

## Descrizione OpenAPI

La descrizione OpenAPI 3.1 in [docs/openapi/](openapi/) si genera interamente dal codice Go. Ogni area di `internal/api` produce un file. Le rotte registrate nella radice di quel pacchetto confluiscono in `core.json`.

1. Registra la rotta sul mux con un percorso costante e un gestore con nome. La prima frase del commento del gestore diventa il riepilogo dell’operazione. Per un errore deciso dal dominio usa la formula «Risponde HTTP 422» e indica il codice dell’errore e la condizione.
2. Usa tipi concreti per la richiesta e la risposta. Per un campo facoltativo di un tipo usato solo in ingresso indica `omitempty` o `omitzero` nel tag JSON. Il generatore segue i parametri generici, le assegnazioni locali e i valori restituiti dai diversi rami. Le alternative compatibili sullo stesso stato HTTP sono descritte con `anyOf`.
3. Se una query produce già JSON, usa `shared.TenantRawJSON[T]` con il tipo del documento e verifica il risultato con `requireSQLDocument[T]` nelle prove d’integrazione. Per i file JSON già serializzati usa `shared.WriteJSONFile[T]`. Queste funzioni conservano il formato del produttore. Il parametro di tipo documenta la forma attesa senza convalidare i byte durante la richiesta.
4. Esegui `make openapi` e includi i file generati nel commit. Per una sola area puoi usare `go run ./scripts/openapi -area demand`. La CI esegue `make openapi-check` e segnala anche i file obsoleti o assenti.

La generazione e il controllo falliscono se manca un riepilogo, una rotta non si risolve, una scrittura ha uno stato sconosciuto o un intero corpo rimane senza schema. Le segnalazioni individuano il punto nel codice Go. Per un nuovo protocollo aggiungi al generatore il riconoscimento del lettore o dello scrittore e una prova del formato. I campi a contenuto variabile, come il valore di una modifica SCIM, possono avere uno schema aperto. Con `-area` il comando li elenca separatamente. Gli eventi ricevuti dai connettori possono contenere proprietà definite dal fornitore.

`go test ./scripts/openapi -run '^TestContract$'` confronta le operazioni con `internal/api/testdata/routes.tsv`, verifica i riferimenti agli schemi e richiede una risposta di successo o un reindirizzamento con `Location`. Le registrazioni senza metodo HTTP, tra cui il sito e il trasporto MCP, sono verificate a parte perché non identificano un’operazione OpenAPI. Il conteggio delle risposte tipizzate riguarda quelle con un valore Go. File, flussi, risposte senza corpo e reindirizzamenti hanno controlli dedicati.

Per le integrazioni esterne segui le [API pubbliche](api.md). Le altre operazioni servono al client web e possono cambiare con esso.
