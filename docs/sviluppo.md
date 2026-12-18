# Sviluppo

Per orientarsi nel codice parti da [Architettura del codice](architecture.md) e dalle regole in [AGENTS.md](../AGENTS.md).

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
- [Avvio del frontend](sviluppo/bootstrap.md): primo caricamento, sessione, router e come si aggiunge una pagina senza appesantire l'avvio.
- [Interfaccia](sviluppo/interfaccia.md): design, temi, schermate, barra della query.
- [Testi e lingue](sviluppo/testi-e-lingue.md): catalogo dei testi, aree registrate in automatico, nuove lingue, formati, testi del server.
- [Esercizio e dati](sviluppo/esercizio.md): come gira il binario, variabili d'ambiente, regole sui dati, migrazioni, Docker, comandi di amministrazione.
- [Test e benchmark](sviluppo/test.md): suite Go e frontend, e2e Playwright, benchmark.
- [Demand e richieste](sviluppo/demand.md): API del demand, processi, impatti, questionari, campi personalizzati, status report.
- [Discovery](sviluppo/discovery.md): interviste, Vision e candidati prima del demand, accesso per persona, fonti private, pubblicazione come richiesta o progetto, assistente AI; la logica sta in `internal/api/discovery*.go`.
- [Valutazione, budget e governo](sviluppo/governance.md): graduatoria, governance, budget e costi, sintesi di scheda.
- [Organi, sedute e agenda](sviluppo/governance-bodies.md): modulo `governance`, organi collegiali, quorum, sedute, decisioni, verbale, correzioni, ratifica fuori seduta, proposte al comitato, agenda prenotabile.
- [Budget collegato all'albero](sviluppo/budget-collegamento.md): «Attinge da» nel budget di un elemento, disponibile del nodo, budget di progetto nella scheda del nodo.
- [Budget e costi](sviluppo/finance.md): modulo `finance`, versioni del budget e catena di approvazione, plafond, costi riservati, ore, valute, earned value, budget gerarchico con periodi, ripartizione e chiusura.
- [Architettura enterprise](sviluppo/architettura-ea.md): capacità, applicazioni, dipendenze, diagrammi.
- [Accessi e persone](sviluppo/accessi.md): OIDC, token API, MFA, webhook, permessi lungo i gruppi, moduli per tenant.
- [Identità aziendale](sviluppo/identita-aziendale.md): OIDC completo con i gruppi dell'IdP mappati a mano sui gruppi di Regia, SCIM 2.0, esterni a zero ruoli, nessuna scalata dei permessi ([guida per chi amministra](identita-aziendale.md)).
- [Revisione degli accessi](sviluppo/revisione-accessi.md): scadenze degli accessi, campagne di conferma o revoca su Regia e sulle applicazioni del catalogo, conti importati da CSV o API, evidenza `iam.access_review` ([guida](revisione-accessi.md)).
- [Nomi per lingua di fasi e opzioni](sviluppo/etichette-lingua.md): `labels` di fasi e opzioni, traduzioni in Campi e nell'editor dei processi.
- [Scorecard e catalogo dei requisiti](sviluppo/scorecard-catalogo.md): editor visuali, pesi, regole con il costruttore, import CSV delle voci.
- [Processi guidati](sviluppo/processi-guidati.md): diagramma adattivo, «Aggiungi un passo», priorità, mappa dei processi, rischi e incidenti a righe.
- [Portafoglio (nel codice «cabina»)](sviluppo/cabina-portafoglio.md): pagina unica del portafoglio; graduatoria, budget dal plafond, capacità e roadmap insieme, scenari, pacchetto della seduta e verbale.
- [Ambiente di prova](sviluppo/ambiente-prova.md): tenant di prova collegato, differenze e promozione selettiva.
- [Primo avvio guidato](sviluppo/primo-avvio.md): «Inizia da qui», modelli per tipo di azienda (banca/assicurazione, demand snello), cosa è applicato e ripristino, stati vuoti.
- [Modello «Persona sola / home lab»](sviluppo/modello-persona-sola.md): in un passo moduli, tipi Attività/Bug/Idea, flusso a quattro fasi, solo la priorità e una board kanban senza sprint con la chiave scelta.
- [Regole a frase](sviluppo/regole-frase.md): «Quando… solo se… allora…» nell'editor dei processi e «Quando si apre» nelle valutazioni.
- [Automazioni](sviluppo/automazioni.md): regole su cambio di campo, a tempo e periodiche; azioni che impostano campi, notificano, commentano, creano elementi collegati e chiamano webhook; idempotenza e niente cicli ([guida](automazioni.md)).
- [Catalogo del portale](sviluppo/catalogo-portale.md): voci di catalogo, editor visivo del modulo, instradamento, richieste simili e una bozza per voce.
- [Visita guidata, termini e «Chi sei per Regia»](sviluppo/visita-guidata.md): la storia di una richiesta in undici passi, il «?» dei termini, i profili in «Da fare».
- [Percorso della richiesta](sviluppo/percorso-richiesta.md): dove siamo, chi è coinvolto, catena richiesta → impatti → epic → story, cosa succede dopo, «Cosa faccio adesso» e termini spiegati.
- [Coinvolgi un team](sviluppo/coinvolgi-team.md): procedura guidata che scrive tipo di valutazione, regola (parere e/o impatto) e nuova versione del processo, con anteprima.
- [Configurazione delegata](sviluppo/configurazione-delegata.md): «Correggi la fase» sulla singola richiesta, pubblicazione che sposta le richieste delle fasi con le uscite cambiate, «Cosa vuoi fare?» e sola lettura nelle Impostazioni, linguaggio dei testi di configurazione.
- [Chi approva](sviluppo/chi-approva.md): politiche di approvazione modificabili da chi amministra l'area, con soglie, passi, esiti, anteprima «Cosa cambia», versioni e audit con prima e dopo; le approvazioni aperte restano con le regole di prima ([guida](approvazioni.md)).
- [Sostituti per assenza](sviluppo/sostituti.md): deleghe a tempo dal Profilo e dalla scheda della persona, senza sovrapposizioni, catene né cicli; avviso al sostituto e «come sostituto di» nella casella ([guida](approvazioni.md#sostituti)).
- [Riassegnare un passo fermo](sviluppo/riassegna-passo.md): chi amministra l'iter affida un passo aperto a una persona, con motivazione, storia e audit ([guida](approvazioni.md#riassegnare-un-passo-fermo)).
- [Responsabili della configurazione](sviluppo/responsabili-configurazione.md): `config_owners` per area e per oggetto, `CanConfigure` unica nel motore, `can_edit` per oggetto negli elenchi, «Le mie aree» e «Lo gestisce»; permessi separati `requirements.admin` e `devsecops.admin` con le implicazioni di compatibilità in `rbac.Expand` ([guida](responsabili-configurazione.md)).
- [Chi fa cosa](sviluppo/chi-fa-cosa.md): registro delle azioni quotidiane per modulo (`rbac.Duties`), copertura dei ruoli per chi amministra, «chi può farlo» per chi non può, code di «Da fare» che senza nessuno vanno all'amministratore ([guida](chi-fa-cosa.md)).
- [Quattro occhi](sviluppo/quattro-occhi.md): modifiche sensibili come proposte da approvare da un secondo responsabile, `SubmitOrApply`, elenco delle voci sensibili dell'amministratore, audit «senza seconda approvazione» ([guida](quattro-occhi.md)).
- [Azioni pronte](sviluppo/azioni-pronte.md): procedure brevi per i responsabili (domanda del questionario, campo obbligatorio, SLA, applicabilità di una norma, passaggio all'indietro) con anteprima eseguita e annullata ([guida](azioni-pronte.md)).
- [Torna a questa versione](sviluppo/torna-versione.md): versioni dei processi e di «Chi approva» riportate in bozza o in vigore, «Ripristina questi valori» dal registro con il «prima» dell'audit ([guida](torna-versione.md)).
- [Registro leggibile delle modifiche](sviluppo/registro-config.md): etichette per tutte le azioni, aree, filtro per area, `config-audit` e «Ultime modifiche qui» ([guida](registro-modifiche.md)).
- [Calendario aziendale](sviluppo/calendario-aziendale.md): chiusure, patrono per sede, settimane diverse, calendari per paese o sede usati da capacità, fogli ore e scadenze ([guida](calendario-aziendale.md)).
- [Avvisi dell'organizzazione](sviluppo/avvisi-organizzazione.md): regole di notifica per processo (fase, creazione, approvazione aperta), obbligatorie in app ([guida](avvisi-organizzazione.md)).
- [Riservatezza della richiesta](sviluppo/riservatezza.md): `elements.confidential_root_id`, `element_visibility`, `app.viewer` e `conf_viewer_ok`, filtro nel motore, nelle ricerche, nelle notifiche e nei moduli ([guida](riservatezza.md)).
- [Percorso guidato e mappa dei processi](sviluppo/percorso-guidato-mappa.md): il percorso è confluito in «Inizia da qui»; tappe di configurazione calcolate dai dati del tenant e mappa d'insieme di tipi, fasi, team, valutazioni e approvazioni.
- [Versioni in vigore](sviluppo/versioni-vigore.md): data di entrata in vigore e di fine, deprecazione, regola di transizione per fase con anteprima, guide allegate; componente riusabile per gli altri moduli.
- [Organizzazioni](sviluppo/organizzazioni.md): il superamministratore dell'istanza crea organizzazioni dall'interfaccia e ci entra; comando `regia platform-admin`.
- [Progetti](sviluppo/progetti.md): progetto sopra le epiche, dalla richiesta approvata o da zero; piano con fasi, work package agili, a cascata o del fornitore, attività, milestone, dipendenze fs/ss/ff; cancelli di fase; avanzamento pesato e Panoramica del PM.
- [Dal demand al progetto](sviluppo/demand-to-project.md): modello di avvio `demand_progetto`, i nove passi di `Apply`, processi di richiesta e progetto, cancelli, ruoli, piano documentale, riapplicazione.
- [Valutazioni sul progetto](sviluppo/valutazioni-progetto.md): ambiti progetto e work package, `open_review` nei processi del progetto, fatti per i cancelli, modello «Demand snello, valutazioni nel progetto» e `regia tenant apply-model`.
- [Board per team](sviluppo/board-team.md): colonne proprie con più fasi, WIP, corsie, modelli Scrum/Kanban/Supporto.
- [Tipi del lavoro](sviluppo/tipi-lavoro.md): board, backlog e «Il mio lavoro» per ogni tipo del modulo work, «Nuovo elemento» con i tipi e i campi della board, tipi di sistema archiviabili senza elementi.
- [Lavoro](sviluppo/lavoro.md): pianificazione e tempo, commenti e notifiche, work management, import, viste salvate, «Da fare», etichette nelle liste (`etichetta:`) e board paginata con tutti gli sprint.
- [Collaborazione sugli elementi](sviluppo/collaboration.md): commenti con menzioni, allegati su disco per sha256, osservatori e notifiche, permessi, limiti e tipi dei file.
- [Timesheet nel motore delle approvazioni](sviluppo/timesheet-approvazioni.md): settimana inviata come richiesta `timesheet` in «Le mie approvazioni», deleghe, notifiche di invio ed esito.
- [Dossier e requisiti sul progetto](sviluppo/dossier-requisiti-progetto.md): risposte dei questionari legate ai dati dichiarati una volta, requisiti su progetto e work package.
- [Requisiti e gate di rilascio](sviluppo/requisiti.md): requisiti, verifica, deroghe, gate; requisiti veri dalle regole dei questionari (origine `questionnaire`).
- [Requisiti, deroghe e copertura](sviluppo/requirements-module.md): modulo `requirements`, stadi e celle, matrice, verifica con firma, deroghe e politica `@exception`, controllo del gate, cataloghi e baseline.
- [Scadenze e classi di deroga](sviluppo/deadlines.md): modulo `deadlines`, classi (durata, rinnovi, preavviso), coda unica delle scadenze con sorgenti registrabili, finestra di rinnovo.
- [AI](sviluppo/ai.md): impostazioni del tenant, adattatori Anthropic e compatibile OpenAI (cache del prompt e streaming), registro e budget, strumenti con i permessi della persona, assistente, domande sul grafo, server MCP, wiki personale, GRC assistito (collegamenti evidenza → controllo, bozze di policy e runbook, notifica DORA), questionari precompilati con fonte e confidenza, casi di test dalla story, resa delle proposte, regressione per rischio, ragionamento configurabile, fornitore finto ([guida per chi amministra](ai.md), [collegare i client MCP](ai-mcp.md)).
- [DevSecOps](sviluppo/devsecops.md): vulnerabilità, connettori GitHub, GitLab, Gitea, ServiceNow, ALM/Quality Center e SonarQube in lettura ([guida Gitea](devsecops-gitea.md), [ServiceNow](devsecops-servicenow.md), [ALM](devsecops-alm.md), [Sonar](devsecops-sonar.md)), gate, politica della pipeline, DORA.
- [Gestione dei test](sviluppo/test-management.md): casi di test come elementi con passi versionati, cartelle e copertura di story, epic, bug e requisiti; esecuzioni nelle tabelle generiche dei test, come il connettore ALM; criteri di accettazione e casi proposti dall'AI; regressione per rischio con i file cambiati dei commit ([guida](test-management.md)).
- [Test di sicurezza pianificati](sviluppo/security-tests.md): modulo `sectest`, ciclo di vita del test `PT-n`, lista di preparazione, rilievi, verifica in blocco dei requisiti, ripetizione periodica ([guida](test-sicurezza.md)).
- [Commit collegati agli elementi](sviluppo/commit-elementi.md): commit e PR unite di GitHub e Gitea con le chiavi degli spazi (`HL-12`), blocco «Codice» nella scheda, lead time DORA dal primo commit; pagina del rilascio, note di rilascio, «In produzione dal…», chiusura con le parole chiave e certificazione del rilascio ([guida](rilasci.md)).
- [Change di esercizio](sviluppo/change.md): modulo `change`, elemento con processo agganciato all'anagrafica dei rilasci, autorizzazione e sua via, perimetro, finestra e piano, verifiche dopo il rilascio, calendario.
- [Modelli di change standard](sviluppo/change-model.md): modulo `changemodel`, condizione, finestra e scadenza, approvazione del CAB, `Check`, proposta di revoca, punti automatici dell'ordine del giorno.
- [Knowledge](sviluppo/knowledge.md): documenti della knowledge base.
- [Editor Knowledge a blocchi](sviluppo/knowledge-blocchi.md): blocchi sopra il Markdown, «/», maniglia, pannello «evidenza di…», nota clean-room.
- [Rischi, conformità e crisi](sviluppo/grc.md): rischi, fornitori ICT, incidenti, conformità, vista di crisi.
- [Vista DPO](sviluppo/vista-dpo.md): registro dei trattamenti, DPIA, violazioni con le 72 ore, flussi di dati.
- [Privacy (codice del modulo)](sviluppo/privacy.md): modulo `privacy`, tabelle, rotte, regole di DPIA e violazioni, flussi; rimanda alla [Vista DPO](sviluppo/vista-dpo.md) per la pagina.
- [Spazio dell'auditor](sviluppo/spazio-auditor.md): incarico, campionamento, richieste di evidenza, rilievi.
- [Controlli vivi](sviluppo/controlli-vivi.md): efficacia proposta dal sistema e confermata, evidenze automatiche, rischio ↔ controlli, mappatura guidata.
- [Continuità operativa](sviluppo/continuita.md): BIA delle capability, RTO e RPO richiesti e dichiarati, incoerenze sul grafo, piani e test di resilienza ([guida](continuita.md)).

Una funzione nuova si documenta in un file nuovo sotto `docs/sviluppo/`; l'indice qui sopra lo aggiorna chi unisce.
