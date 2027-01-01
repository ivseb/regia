# Catalogo delle tabelle

Il pacchetto [schema](../internal/platform/db/schema) descrive le tabelle dello
schema PostgreSQL `public` create dalle [migrazioni](../migrations). Include le
tabelle partizionate e le partizioni predefinite. Il migratore gestisce a parte
il proprio registro `schema_migrations`. Restano fuori dal catalogo le viste,
le sequenze e le partizioni create durante l'esercizio.

## Leggere un descrittore

Per seguire una campagna Demand, cerca `var DemandCampaigns` nel pacchetto.
Ogni campo di colonna espone il nome SQL, il tipo restituito da
`format_type` (comprese precisione e dimensioni) e la possibilità di avere
un valore nullo. L'ordine segue quello delle colonne in PostgreSQL.

| Espressione Go | Valore |
| --- | --- |
| `schema.DemandCampaigns.TableName` | `demand_campaigns` |
| `schema.DemandCampaigns.TenantID.Name` | `tenant_id` |
| `schema.DemandCampaigns.TenantID.SQLType` | `uuid` |
| `schema.DemandCampaigns.TenantID.Nullable` | `false` |
| `schema.DemandCampaigns.GroupField.Nullable` | `true` |

Tratta i descrittori come dati di sola lettura. I nomi sono privi di virgolette
e qualificazione. Quando componi una query, quota gli identificatori con
`pgx.Identifier{...}.Sanitize()` e passa i valori come parametri.

Dopo una rinomina e la rigenerazione, il compilatore segnala gli usi del campo
Go rimosso. I tipi SQL sono metadati. Il catalogo da solo non verifica il tipo
della destinazione di una lettura, la validità di una query testuale, gli
indici, le chiavi o le regole di accesso.

## Aggiornare dopo una migrazione

Dalla radice del repository, con i binari di PostgreSQL 16 nel `PATH` oppure
con `REGIA_PG_BIN` impostata sulla loro cartella, esegui come utente ordinario

```sh
make schema
git diff -- internal/platform/db/schema
git status --short -- internal/platform/db/schema
make schema-check
```

Includi nel commit anche gli eventuali file nuovi e le rimozioni. I file
`tables_*_gen.go` sono riservati al generatore. La divisione per iniziale della
tabella e per numero di righe mantiene circoscritte le modifiche.

Il [generatore](../scripts/schema/main.go) avvia un cluster temporaneo su un
socket Unix privato, applica `migrations.FS` con `db.Migrate`, legge
`pg_class` e `pg_attribute`, poi ferma ed elimina il cluster. Non richiede una
connessione all'istanza di Regia. Il [codice di generazione](../scripts/schema/render.go)
rifiuta nomi ambigui in Go. La CI ripete la procedura con `make schema-check`
e segnala i file diversi, mancanti o superflui senza scrivere nel repository.
Per le prove del generatore basta `go test ./scripts/schema` senza PostgreSQL.

## Query tipizzate

Le query nuove si scrivono in SQL nei pacchetti dell'area e si eseguono nella
transazione pgx del chiamante. Il servizio continua a decidere permessi e
visibilità. Per esempio, `requestsql.New(tx).SearchOrgUnits` esegue la ricerca
descritta in [units.sql](../internal/modules/demand/internal/requestsql/units.sql).
I parametri con nome sono espressioni `sqlc.arg`. Quando un parametro può
rappresentare anche un valore SQL nullo, usa `sqlc.narg`.

| Responsabilità | Sorgenti |
|---|---|
| Dati e stime della richiesta, periodi, unità e impatti | [requestsql](../internal/modules/demand/internal/requestsql) |
| Campagne, censimento e fotografie | [campaignsql](../internal/modules/demand/internal/campaignsql) |
| Partecipanti, scadenze e solleciti | [planningsql](../internal/modules/demand/internal/planningsql) |
| Voci del piano, fasi, cancelli, dipendenze e avanzamento dei progetti | [itemssql](../internal/modules/projects/internal/itemssql) |
| Fornitori, SAL, deliverable, tranche, parti e conflitti fra progetti | [suppliersql](../internal/modules/projects/internal/suppliersql) |
| Creazione del progetto, baseline, varianti e impostazioni | [changesql](../internal/modules/projects/internal/changesql) |
| Brief, panoramica e controlli di avanzamento del progetto | [projectsql](../internal/modules/projects/internal/projectsql) |
| Nodi del budget per area, movimenti, costi, tariffe, ore valorizzate ed earned value | [allocsql](../internal/modules/finance/internal/allocsql) |
| Budget delle richieste, versioni, trasferimenti, chiusura del periodo e restituzioni | [budgetsql](../internal/modules/finance/internal/budgetsql) |
| Soldi chiesti in più per un lavoro approvato, e versioni del budget che ne nascono | [asksql](../internal/modules/finance/asks/internal/asksql) |
| Unità organizzative, categorie di costo, esercizi e importazioni della Finanza | [structuresql](../internal/modules/finance/internal/structuresql) |
| Richieste di approvazione, passi, firme, decisioni e cose in attesa | [approvalsql](../internal/engine/approval/internal/approvalsql) |
| Regole di approvazione, condizioni, sostituti, riassegnazioni e copertura | [policysql](../internal/engine/approval/internal/policysql) |
| Definizioni, versioni, tipi e ruoli dei processi | [processsql](../internal/engine/internal/processsql) |
| Quattro occhi, riservatezza, incarichi di configurazione, interventi d'ufficio e automazioni | [controlsql](../internal/engine/internal/controlsql) |
| Campi, tipi di elemento, opzioni, relazioni e form | [fieldsql](../internal/engine/internal/fieldsql) |
| Elementi, valori dei campi, versioni, commenti, allegati e storia | [elementsql](../internal/engine/internal/elementsql) |
| Notifiche, preferenze, canali e invii | [notifysql](../internal/engine/notify/internal/notifysql) |
| Webhook, consegne e tentativi | [webhooksql](../internal/engine/webhooks/internal/webhooksql) |
| Timesheet, team, assenze e capacità | [timesql](../internal/modules/work/internal/timesql) |
| Board, sprint, ordinamento e modifiche in blocco | [boardsql](../internal/modules/work/internal/boardsql) |
| Status report, cruscotti e indicatori | [reportsql](../internal/modules/report/internal/reportsql) |
| Portale delle richieste: bozze, catalogo, chiarimenti e chiusura | [portalsql](../internal/modules/report/internal/portalsql) |
| Incidenti, notifiche normative e bozze | [incidentsql](../internal/modules/risk/internal/incidentsql) |
| Rischi, fornitori, contratti, entità e scadenze | [risksql](../internal/modules/risk/internal/risksql) |
| Norme, controlli, evidenze, campagne e audit di conformità | [grcsql](../internal/modules/grc/internal/grcsql) |
| Pagine, spazi, versioni, bozze, commenti, letture e ricerca della conoscenza | [knowledgesql](../internal/modules/knowledge/internal/knowledgesql) |
| Importazioni: esecuzioni, profili, chiavi d’origine, scrittura degli elementi e annullamento | [importsql](../internal/modules/importer/internal/importsql) |
| Ambienti di prova: collegamento, copia, confronto e promozione della configurazione | [sandboxsql](../internal/modules/sandbox/internal/sandboxsql) |
| Piani di collaudo, casi, esecuzioni, difetti e importazioni dei risultati | [testsql](../internal/modules/testmgmt/internal/testsql) |
| Organi, sedute, ordine del giorno, proposte, ratifiche e agenda prenotabile | [govsql](../internal/modules/governance/internal/govsql) |
| Cataloghi dei requisiti, matrice, celle, verifiche e deroghe | [reqsql](../internal/modules/requirements/internal/reqsql) |
| Applicazioni, capacità, relazioni, impatti, diagrammi e tecnologie | [archsql](../internal/modules/architecture/internal/archsql) |
| Valutazioni, modelli e tipi di verifica | [reviewsql](../internal/modules/reviews/internal/reviewsql) |
| Campagne di revisione degli accessi, voci, conti delle applicazioni e giro periodico | [accesssql](../internal/modules/access/internal/accesssql) |
| Cabina di regia, beneficio atteso, classifica, scenari e scorecard | [portfoliosql](../internal/modules/portfolio/internal/portfoliosql) |
| Programmi, bug condivisi, pubblicazioni e incarichi | [programsql](../internal/modules/programs/internal/programsql) |
| Riorganizzazioni, anteprima del perimetro e storia degli accessi | [reorgsql](../internal/modules/reorg/internal/reorgsql) |
| Modelli di avvio, guida, incarichi e controlli della prova | [setupsql](../internal/modules/setup/internal/setupsql) |
| Problemi, collegamenti e lavoro creato a partire da essi | [problemsql](../internal/modules/problems/internal/problemsql) |
| Accessi d’emergenza, riesami e ruoli marcati | [emergencysql](../internal/modules/emergency/internal/emergencysql) |
| Modelli di change standard: definizione, finestra e revoca | [changemodelsql](../internal/modules/changemodel/internal/changemodelsql) |
| Change: anagrafica, verifiche, perimetro e preparazione del tipo | [changemgmtsql](../internal/modules/change/internal/changemgmtsql) |
| Discovery: aree di lavoro, fonti, note, incarichi e pubblicazioni | [discoverysql](../internal/modules/discovery/internal/discoverysql) |
| Registro dei trattamenti, DPIA, violazioni e flussi di dati | [privacysql](../internal/modules/privacy/internal/privacysql) |
| Fornitori, affidamenti, incarichi di collaudo e lavoro del portale | [vendorsql](../internal/modules/suppliers/internal/vendorsql) |
| Test di sicurezza, lista di controllo, rilievi e ripetizione periodica | [sectestsql](../internal/modules/sectest/internal/sectestsql) |
| BIA, test di resilienza, configurazione e piani di continuità | [continuitysql](../internal/modules/continuity/internal/continuitysql) |
| Piano documentale: righe, versioni e documenti richiesti | [docplansql](../internal/modules/docplan/internal/docplansql) |
| Persone, inviti e link, scadenze, accesso agli oggetti e simulazione | [membersql](../internal/platform/admin/internal/membersql) |
| Ruoli, ruoli sugli oggetti, gruppi, MFA e separazione dei compiti | [rolesql](../internal/platform/admin/internal/rolesql) |
| Identità aziendale, accesso OIDC, mappature dei gruppi e SCIM | [idpsql](../internal/platform/admin/internal/idpsql) |
| Sessioni, permessi, MFA, identità esterne, token API e OAuth | [authsql](../internal/platform/auth/internal/authsql) |
| Organizzazioni, account, ruoli iniziali, impostazioni e lingue | [tenantsql](../internal/platform/tenant/internal/tenantsql) |
| Registro: scrittura, catena e ricerca | [auditsql](../internal/platform/audit/internal/auditsql) |
| Calendario aziendale e festività | [calendarsql](../internal/platform/calendar/internal/calendarsql) |
| Separazione dei compiti | [separationsql](../internal/platform/separation/internal/separationsql) |
| Responsabilità dei ruoli | [rbacsql](../internal/platform/rbac/internal/rbacsql) |
| Lingue dell'organizzazione | [i18nsql](../internal/platform/i18n/internal/i18nsql) |
| AI: impostazioni, fornitori, budget, chiamate, conversazioni e proposte | [aisql](../internal/ai/internal/aisql) |
| Wiki personale dell’AI: pagine, revisioni, condivisioni e stato | [wikisql](../internal/ai/wiki/internal/wikisql) |
| Ruoli, campi, politica del budget e modello di pagina del modello di avvio | [demandprojectsql](../internal/modules/demandproject/internal/demandprojectsql) |
| Modello di avvio SDLC regolato | [regulatedsql](../internal/modules/regulated/internal/regulatedsql) |
| DevSecOps: bonifica delle vulnerabilità (ricette, campagne, decisioni sulle correzioni, Renovate, interventi) | [remedysql](../internal/modules/devsecops/internal/remedysql) |
| DevSecOps: sintesi della sicurezza, domande a chi risponde delle applicazioni, risposta alle deroghe | [posturesql](../internal/modules/devsecops/internal/posturesql) |
| DevSecOps: piani di rilascio, finestre e autorizzazione del cambio | [plansql](../internal/modules/devsecops/internal/plansql) |
| DevSecOps: operazioni sulle pipeline, impostazioni e limiti orari | [opssql](../internal/modules/devsecops/internal/opssql) |
| DevSecOps: dati dimostrativi degli scenari | [scenariosql](../internal/modules/devsecops/scenarios/internal/scenariosql) |
| Connettore GitHub: integrazioni, repository, profili delle pipeline, adozione e sincronizzazione | [githubsql](../internal/modules/devsecops/connectors/github/internal/githubsql) |
| Connettore GitLab: integrazioni, progetti, corrispondenze e sincronizzazione | [gitlabsql](../internal/modules/devsecops/connectors/gitlab/internal/gitlabsql) |
| Connettore Gitea: integrazioni, repository, corrispondenze e sincronizzazione | [giteasql](../internal/modules/devsecops/connectors/gitea/internal/giteasql) |
| Connettore ServiceNow: integrazioni, servizi, incidenti, change e sincronizzazione | [servicenowsql](../internal/modules/devsecops/connectors/servicenow/internal/servicenowsql) |
| Connettore Sonar: integrazioni, progetti e qualità del codice | [sonarsql](../internal/modules/devsecops/connectors/sonar/internal/sonarsql) |
| Connettore ALM: integrazioni, insiemi di test, esecuzioni e difetti | [almsql](../internal/modules/devsecops/connectors/alm/internal/almsql) |
| DevSecOps: pipeline, criteri e aderenza, scansioni del codice, controllo delle vulnerabilità | [pipelinesql](../internal/modules/devsecops/internal/pipelinesql) |
| DevSecOps: viste per servizio (bacheca, installazioni, ambienti) | [devboardsql](../internal/modules/devsecops/internal/devboardsql) |
| DevSecOps: metriche DORA, cruscotto e tentativi di correzione | [metricssql](../internal/modules/devsecops/internal/metricssql) |
| Rilasci, piani, certificazione e fascicolo del CAB di DevSecOps | [releasesql](../internal/modules/devsecops/internal/releasesql) |
| Registro delle vulnerabilità, eccezioni, piani e SBOM | [vulnsql](../internal/modules/devsecops/internal/vulnsql) |
| DevSecOps: servizi, ambienti, change, rilasci, deploy, inventario e configurazione | [deploysql](../internal/modules/devsecops/internal/deploysql) |
| DevSecOps: impostazioni, politica degli SLA, fatti delle vulnerabilità e qualità del codice | [coresql](../internal/modules/devsecops/internal/coresql) |
| Cancelli di rilascio: politiche, valutazione, evidenze, deroghe e viste | [gatesql](../internal/modules/devsecops/internal/gatesql) |
| Ritorni alla richiesta, decisioni del business e proposte dalle valutazioni | [sendbacksql](../internal/modules/sendback/internal/sendbacksql) |
| Query tipizzate delle voci di «Da fare» | [todosql](../internal/modules/todo/internal/todosql) |
| Regole, coda dei reparti e incarichi da regola dell'identità aziendale | [identityrulessql](../internal/modules/identityrules/internal/identityrulessql) |
| Incarichi sulle unità, impatto, condivisioni e unità responsabile | [assignmentssql](../internal/modules/assignments/internal/assignmentssql) |
| Bozze della guida alla stesura, collaboratori e corrispondenze con il catalogo | [guidedsql](../internal/modules/guided/internal/guidedsql) |
| Viste salvate, preferiti e predefinite delle liste | [viewssql](../internal/modules/views/internal/viewssql) |
| Passaggio di consegne di una persona | [handoversql](../internal/modules/handover/internal/handoversql) |
| Commenti e allegati degli elementi | [collabsql](../internal/modules/collab/internal/collabsql) |
| Pianificazione delle richieste: finestre, carico dei team, cabina | [planboardsql](../internal/modules/planning/internal/planboardsql) |
| Scadenze di deroghe, eccezioni e override; classi di deroga | [deadlinessql](../internal/modules/deadlines/internal/deadlinessql) |
| Pagina Responsabilità: copertura degli incarichi e regole di governo | [responsibilitiessql](../internal/modules/responsibilities/internal/responsibilitiessql) |
| Mappa d'insieme dei processi | [processmapsql](../internal/modules/processmap/internal/processmapsql) |
| Visibilità di un elemento e ruoli | [visibilitysql](../internal/engine/internal/visibilitysql) |

Installa sqlc v1.30.0 nel PATH. Imposta `PILOT_URL` con la connessione a un
database di sviluppo sul quale hai applicato tutte le migrazioni. Usa dati
sintetici. Il generatore legge le migrazioni e interroga anche PostgreSQL
per determinare i tipi di parametri ed espressioni.

```sh
scripts/generate-queries.sh requestsql
scripts/generate-queries.sh --check
```

Senza nome del pacchetto il [comando](../scripts/generate-queries.sh) elabora
tutte le aree registrate. Salva insieme i sorgenti SQL e i file Go prodotti.
Se elimini un file SQL, rimuovi anche il corrispondente file generato obsoleto.
Con `--check` la generazione avviene in una cartella temporanea. Una query
invalida, un file diverso, mancante o estraneo fanno fallire la verifica.
La CI esegue il controllo su un database temporaneo con tutte le migrazioni.

Una build Go da sola usa i file sul disco, anche se sono obsoleti. Dopo una
modifica allo schema esegui sia `make schema-check` sia il controllo delle query.
Il [confronto su Demand](../scripts/demandpilot/README.md) include una prova di
rinomina e le misure di generazione e lettura.

Il registro in [limits.json](../scripts/structure/limits.json) limita il numero
di chiamate manuali per pacchetto. Il confronto con la base Git blocca anche
nuove espressioni passate al driver che sostituiscono chiamate rimosse.
Nei pacchetti convertiti usa sqlc anche per le scritture. Per le operazioni
PostgreSQL non rappresentabili, documenta il vincolo nel punto d'uso e usa
i nomi di tabella e colonna del catalogo. Non aumentare il limite del pacchetto.

## Verificare una modifica di colonna

Su un ramo e un database temporanei, una migrazione aggiuntiva ha rinominato
`ext_demand.estimate_high_cents` in `forecast_high_cents`. Con i vecchi file
Go il modulo compilava ancora. La generazione ha segnalato tutte e nove le
query interessate, otto in `requests.sql` e una in `census.sql`. Dopo aver
aggiornato le nove query e rigenerato i file Go, il compilatore ha segnalato
dieci riferimenti ai vecchi campi Go. Uno stesso campo può essere letto
più volte. Una funzione che restituisce un singolo valore può invece
conservare la stessa firma anche dopo la rinomina.
