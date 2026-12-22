# Gestione dei test

Il test management nativo di Regia, accanto al connettore ALM in lettura ([devsecops.md](devsecops.md), [guida ALM](../devsecops-alm.md)). Guida per chi lo usa: [docs/test-management.md](../test-management.md).

Codice:
- `internal/modules/testmgmt`: piano dei test (cartelle, casi, passi, versioni, copertura);
- `internal/api/testmgmt/testing.go`;
- migrazioni `0125_casi_di_test.sql`, `0126_cicli_ed_esecuzioni.sql`, `0127_strumento_dei_test.sql`, `0128_migrazione_da_alm.sql` e `0129_test_senza_doppioni.sql` (riservate 0125–0139), più `0150_casi_di_test_ai.sql` per i casi proposti dall'AI e `0151_regressione_per_rischio.sql` per la regressione per rischio (con i file cambiati dei commit);
- casi di test proposti dall'AI per una story: `internal/ai/testcases.go` e `internal/api/testmgmt/testing_ai.go`, descritti in [ai.md](ai.md#casi-di-test-dalla-story-internalaitestcasesgo-internalapitestmgmttesting_aigo-ondata-a);
- regressione per rischio: `internal/modules/testmgmt/regression.go`, `internal/api/testmgmt/testing_regression.go`, `internal/modules/devsecops/release/changes.go`, `internal/ai/regression.go` (sotto, [Regressione per rischio](#regressione-per-rischio-0151));
- pagine in `web/src/pages/test/`, client `web/src/api/testingApi.ts`, testi `web/src/i18n/{it,en}/testing.ts` ed `errors-testing.ts`;
- dati di esempio `scripts/dev-demo-test.sh` (con i criteri di accettazione delle story verificate) e `scripts/dev-demo-changed-files.sh` (file cambiati dei commit demo, richiamato da `dev-demo-news.sh`).

## Modello

**Principio:** i casi sono elementi del motore; tutto ciò che è esecuzione sta nelle **tabelle generiche dei test** della migrazione 0120 (`test_sets`, `test_set_items`, `test_runs`, `test_defects`). Il connettore ALM le scrive con origine `alm`, la gestione nativa con `native`, la migrazione dello storico con `import`. Certificazione del rilascio (`certification_tests.go`), regola del gate `tests` (`gate_tests.go`) ed evidenza `devsecops.tests` le leggono senza guardare l'origine.

- **Caso di test:** elemento di tipo `test_case` (modulo `devsecops` in `element_types`, così non finisce su board e backlog), con estensione `ext_test_case`:
  - `folder_id`, `application_id`;
  - `kind` (`manual`, `automated`) e `automation_key`, unico per applicazione (indice `ext_test_case_automation_uq`);
  - `preconditions` e `steps` (jsonb `[{action, expected, data}]`), `steps_version`;
  - `source_key` per la migrazione da ALM (il caso resta modificabile: dopo la migrazione si cura in Regia), `links` per gli allegati rimasti in ALM (0128).
- **Versioni dei passi:** `test_case_versions` (caso, versione, precondizioni, passi, autore). Ogni salvataggio che cambia passi o precondizioni incrementa `steps_version` e aggiunge una riga. Il PUT con `steps_version` diverso da quello attuale risponde `validation.testing.version_conflict`.
- **Cartelle:** `test_folders` per spazio, ad albero (`parent_id`), nome unico fra fratelli senza maiuscole, al massimo 12 livelli, niente cicli. Si cancella solo una cartella vuota.
- **Copertura:** relazione `verifies` (caso → qualunque elemento tranne un altro caso). La copertura di un elemento conta i casi collegati a lui o ai suoi figli diretti (le story di un'epic).
- **Spazi:** la preparazione aggiunge `test_case` agli spazi che hanno il tipo `story`. Uno spazio di lavoro (`kind = project`) senza il tipo lo riceve al primo caso o alla prima cartella.
- **Processo di partenza** `test_case_standard`: Bozza → In revisione → Pronto, più Obsoleto. Il piano nasconde gli obsoleti se non si filtra per fase.
- **Un caso nato da «Nuovo elemento»** (senza l'API dei test) riceve l'estensione vuota alla prima lettura.
- **Ciclo** = riga di `test_sets` con `origin = 'native'` e `source_key = id`:
  - `release` è la versione, `environment`, `change_number` (in maiuscolo), `application_element_id`, `starts_on`/`ends_on`, `description`, `created_by` (0126);
  - `status` è `open` o `closed`; i test set `import` si mostrano come cicli chiusi.
- **Caso pianificato** = riga di `test_set_items` con `test_case_id`, `assignee_id`, `position`; `status` è l'esito dell'ultima esecuzione conclusa (`no_run` all'inizio). È il dato che contano `certTests` e `ruleTests`.
- **Esecuzione** = riga di `test_runs` (`origin = 'native'`) con `test_case_id`, `case_version`, `tester_member_id`, `started_at`, `completed_at` (nullo finché è in corso, con `status = 'not_completed'`), `notes`. I passi sono copiati in `test_run_steps` (posizione, azione, atteso, dati, esito `passed|failed|blocked|na|no_run`, risultato effettivo, `bug_id`).
  - Esito alla conclusione (`runOutcome`): fallito > bloccato > tutti N/A = `na` > tutti superati o N/A = `passed` > `not_completed`. Con i passi non si può dichiarare `passed` se i passi non lo dicono.
  - Un'esecuzione annullata si cancella e il caso torna all'esito dell'ultima conclusa; non si annulla se ha aperto bug.
- **Bug dal passo:** elemento `bug` del motore (descrizione con i testi `testing.bug.*` del server) e riga di `test_defects` con `origin = 'native'`, `element_id`, `test_set_ids = {ciclo}`, `change_numbers` dal ciclo. Relazione `verifies` dal caso al bug.
  - Il trigger `elements_test_defects` allinea stato e titolo. Il bug condiviso resta aperto fino alla verifica. La gravità esplicita prevale sulla priorità. Se manca, `test_defect_severity()` propone la gravità iniziale dal valore della priorità. Spostare il bug nel backlog o cambiare la priorità lascia invariata la gravità registrata.
  - Cambiare il numero di change del ciclo riallinea `change_numbers` dei suoi difetti nativi.
- **Ultimo esito di un caso** (`lastOutcomes`): l'esecuzione conclusa più recente in qualunque ciclo (nativo o importato).

## Migrazione da ALM (0128)

`almimport.go`. Legge un progetto con l'integrazione del connettore ALM in lettura (`alm.Service.Session`: stessa configurazione e stessi segreti, sola lettura, sessione chiusa alla fine) e scrive nella gestione dei test. Gira in background in un lavoro registrato in `alm_imports` (stato `queued`, `running`, `done`, `failed`, `cancelled`, `rolled_back`; fase; numeri in `counts`), una transazione ogni 200 entità, con il controllo dell'annullamento fra un lotto e l'altro. All'avvio del server `ResumeImports` riprende quelli rimasti in coda o in corso.

| Fase | Da ALM | In Regia |
|---|---|---|
| `folders` | `test-folders` (la radice «Subject» si salta) | `test_folders` nello spazio scelto; una cartella con lo stesso nome nello stesso punto si adotta |
| `cases` | `tests` | elementi `test_case` (titolo, descrizione senza HTML, `subtype-id` MANUAL = manuale, altrimenti automatico); stato Ready → «Pronto», Repair/Review → «In revisione» (transizione di sistema, ignorata se il processo non la prevede) |
| `steps` | `design-steps` per `step-order` | passi (azione = descrizione, atteso), versione 1 |
| `sets` | `test-set-folders`, `test-sets` | `test_sets` di origine `import`, chiusi, con cartella, numero di change (come il connettore: campo del test set o nome, con l'espressione configurata) e applicazione scelta |
| `items` | `test-instances`, `release-cycles`, `releases` | `test_set_items` con lo stato attuale, ciclo e release sul test set |
| `runs` | `runs` (da `history_from`) | `test_runs` di origine `import`, con `tester_member_id` dall'abbinamento delle persone o il nome utente di ALM |
| `run_steps` | `run-steps`, a gruppi di 100 esecuzioni (`parent-id[… or …]`) | `test_run_steps` |
| `defects` | `defects`, `defect-links` | `test_defects` di origine `import` (aperto secondo gli stati chiusi dell'integrazione, gravità normalizzata); un difetto aperto diventa anche un bug di Regia (`element_id`, poi lo allinea il trigger della 0126), verificato dai casi falliti dei suoi test set |
| `attachments` | `attachments` di test ed esecuzioni | `links` su `ext_test_case` e `test_runs`: nome, dimensione e indirizzo REST in ALM; i file non si copiano |

- **Chiavi:** ogni riga ha `source_key = alm:<integrazione>/<dominio>/<progetto>/<collezione>/<id>`. Rieseguire (`retry`) aggiunge ciò che manca e aggiorna test set, esecuzioni e difetti; i casi già migrati non si sovrascrivono (si curano in Regia).
- **Annullamento** (`rollback`): cancella esecuzioni, test set, difetti e cartelle con il prefisso; casi e bug nati dalla migrazione si cancellano come elementi (`deleted_at`); tutte le migrazioni del progetto passano a `rolled_back`.
- **Anteprima:** `almapi.Client.Count` (una pagina di un'entità, `TotalResults`) per collezione; gli utenti delle esecuzioni (fino a 50000) con il membro proposto per parte locale dell'email o nome.
- **Testo:** `htmlText` toglie l'HTML dei campi di ALM e tiene gli a capo.
- **Finto ALM:** `fakealm.DemoPlan` aggiunge Test Plan, passi di progetto, passi delle esecuzioni e un allegato (`regia dev fake-alm` lo carica).

## Strumento dei test (0127)

- `testing_settings` (una riga per tenant): `source` (`alm`, `native`, `both`; senza riga vale `both`) e `junit_space_id`.
- `testing_app_source`: eccezione per applicazione.
- `test_origin_counts(origin, application_id)`: l'origine conta per l'applicazione? `alm` → solo `alm`; `native` → `native` e `import`; `both` → tutto. Un test set senza applicazione segue il tenant.
- `test_defect_counts(origin, test_set_ids)`: un difetto conta se la sua origine conta per almeno uno dei suoi test set (o per il tenant, se non ne ha).
- **Niente doppioni (0129):** `test_set_superseded(origin, source_key)` e `test_defect_superseded(origin, source_key)` sono veri per una riga `alm` che ha la copia migrata (`import` con la chiave `alm:<integrazione>/<dominio>/<progetto>/test-sets/<id>` o `…/defects/<id>`, dalla chiave del connettore `…/set/<id>` o `…/defect/<id>`). Quella riga non conta: vale la copia migrata.
- Le usano `certTests`, `certDefects` (`certification_tests.go`) e `ruleTests` (`gate_tests.go`): sono gli unici punti in cui si filtra l'origine. Il messaggio del gate senza test è neutro rispetto alla fonte.
- Il connettore scrive solo righe `origin = 'alm'` (chiave `(origin, source_key)`) e aggiorna i difetti per `integration_id`, che le righe native e migrate non hanno: non tocca mai la gestione dei test di Regia.

## JUnit (0127)

- `ParseJUnit` (`junit.go`): radice `<testsuites>` o `<testsuite>`, suite annidate, `timestamp` della suite come data dell'esecuzione; `<failure>`/`<error>` → `failed`, `<skipped>` → `na`; al massimo 5000 test per file.
- Caso automatico: `ext_test_case.kind = 'automated'`, `automation_key = classname.name` (unico per applicazione), creato con un attore di sistema (chi spinge i risultati non serve che scriva elementi), nella cartella «Automatici / suite» (`testing.junit.folder`).
- Ciclo automatico: `test_sets.automated = true`, `source_key = junit:<app>:<versione>:<ambiente>:<change>:<nome>`.
- Esecuzioni: `test_runs.source_key = junit:<sha256 del file, 16 byte>:<indice>`, `on conflict do nothing`: lo stesso file rimandato non duplica nulla. Il caso pianificato prende l'esito più recente per `last_run_at`.
- Permesso: `devsecops.write` o `testing.execute` (`CanPushJUnit`).

## Modulo e permessi

- Modulo `testing` in `internal/api/shared/modules.go`, prefisso API `testing`, **spento di default**. Accenderlo chiama `testmgmt.Provision`; `POST /testing/setup` fa lo stesso come riserva. Il modello di avvio banca/assicurazione lo accende (`internal/api/setup/setup_models.go`).
- Permessi in `internal/platform/rbac/testing.go`: `testing.write`, `testing.execute`, `testing.admin`. Ruoli di sistema `test_manager` (Responsabile dei test) e `tester`. Quest’ultimo esegue le prove e segnala anomalie dal passo senza ottenere `element.write`.
- [Programmi e collaudo](programs.md) descrive gli incarichi sul portale, le firme per consegna e le riserve. Per eseguire un caso dal portale occorrono sia l’assegnazione puntuale sia un incarico valido nell’area del piano.
- Lettura: `element.read` e i diritti sullo spazio (`engine.Rights`); gli elementi con visibilità limitata passano da `engine.CanRead`.
- Nomi inglesi in `internal/platform/i18n/names_en_testing.go`.

## API (`/api/v1/testing`)

| Metodo e percorso | Cosa fa | Permesso |
|---|---|---|
| `POST /setup` | prepara il modulo | `testing.admin` o `tenant.admin` |
| `GET /spaces` | spazi con il piano, con il numero di casi e se si scrive | lettura |
| `GET /plan?space=&folder=&deep=&q=&kind=&state=&limit=&offset=` | cartelle e casi; `folder=none` = senza cartella; `deep=true` con le sottocartelle | lettura |
| `POST /folders`, `PUT /folders/{id}`, `DELETE /folders/{id}` | cartelle | `testing.write` e scrittura sullo spazio |
| `POST /cases` | nuovo caso (`space`, `folder_id`, `title`, `description`, `kind`, `application`, `automation_key`, `preconditions`, `steps`, `verifies`) | `testing.write` |
| `GET /cases/{ref}` | dettaglio con passi, cartella e percorso, cosa verifica, `can.edit` | lettura |
| `PUT /cases/{ref}` | `folder_id`, `kind`, `application`, `automation_key`, `preconditions`, `steps`, `steps_version` | `testing.write` |
| `GET /cases/{ref}/versions` | versioni dei passi, dalla più recente | lettura |
| `POST /cases/{ref}/verifies` `{"target"}`, `DELETE /cases/{ref}/verifies?target=` | copertura | `testing.write` |
| `GET /coverage/{ref}` | casi che verificano l'elemento, con l'ultimo esito e il riepilogo | lettura |

| `GET /cases/{ref}/runs` | storia delle esecuzioni del caso | lettura |
| `GET /cycles?application=&status=open\|closed&mine=true&q=` | cicli nativi e importati, con i numeri e i casi da eseguire per l'attore | lettura |
| `POST /cycles`, `PUT /cycles/{id}` | `name`, `application` (chiave, id o codice), `version`, `environment`, `change_number`, `starts_on`, `ends_on`, `description`, `status` | `testing.write` |
| `GET /cycles/{id}` | ciclo con casi pianificati, difetti, `can.edit`, `can.execute` | lettura |
| `POST /cycles/{id}/items` | `{"cases":[…]}` oppure `{"folder","deep"}`, più `assignee`; risponde `added`, `skipped` (al massimo 2000 casi per ciclo) | `testing.write` |
| `PUT /items/{id}` `{"assignee"}`, `DELETE /items/{id}` | assegnatario; togliere un caso senza esecuzioni | `testing.write` |
| `POST /items/{id}/runs` | avvia o riprende l'esecuzione (ciclo aperto) | `testing.execute` |
| `GET /mine` | casi da eseguire assegnati all'attore nei cicli aperti | lettura |
| `GET /runs/{id}` | esecuzione con i passi; se in corso anche `bug_spaces` e `bug_priorities` | lettura del caso |
| `PUT /runs/{id}/steps/{n}` `{"status","actual"}` | esito e risultato effettivo del passo | `testing.execute` |
| `POST /runs/{id}/steps/{n}/bug` `{"space","title","priority","notes"}` | bug dal passo | `testing.execute` e scrittura sullo spazio |
| `POST /runs/{id}/finish` `{"status","notes"}` | conclude; `status` serve solo senza passi | `testing.execute` |
| `DELETE /runs/{id}` | annulla un'esecuzione in corso senza bug | `testing.execute` |
| `GET /settings` | strumento dei test, eccezioni, numeri di ALM e di Regia | lettura |
| `PUT /settings` `{"source","junit_space"}` | strumento dell'organizzazione | `testing.admin` o `tenant.admin` |
| `PUT /settings/applications/{ref}` `{"source"}` | eccezione per applicazione (`""` la toglie) | `testing.admin` o `tenant.admin` |
| `GET /alm-imports/sources` | integrazioni ALM e progetti | `testing.admin` o `tenant.admin` |
| `POST /alm-imports/preview` `{"integration","project","options":{"history_from"}}` | conteggi per collezione, persone, già migrati | `testing.admin` o `tenant.admin` |
| `POST /alm-imports` `{"integration","project","space","application","options":{"history_from","runs","run_steps","defects","users":{login: membro}}}` | avvia la migrazione (`202`) | `testing.admin` o `tenant.admin` |
| `GET /alm-imports`, `GET /alm-imports/{id}` | migrazioni con stato, fase e numeri | `testing.admin` o `tenant.admin` |
| `POST /alm-imports/{id}/cancel\|retry\|rollback` | ferma, riesegue, annulla | `testing.admin` o `tenant.admin` |
| `GET /ai/proposals?element=`, `POST /ai/proposals` `{"element"}`, `POST /ai/proposals/decide` | casi proposti dall'AI per una story, vedi [ai.md](ai.md) | `testing.write` (la lettura: chi le ha chieste) |
| `GET /cycles/{id}/regression`, `POST /cycles/{id}/regression`, `POST /cycles/{id}/regression/decide` `{"accept":[id],"discard":[id]}` | regressione per rischio, vedi sotto | `testing.write` (la lettura: chi le ha chieste) |
| `POST /junit?application=&version=&environment=&change=&cycle=&space=` | corpo JUnit XML (`Content-Type: application/xml`, anche gzip, fino a 32 MB); risponde `202` con `cycle`, `tests`, `passed`, `failed`, `skipped`, `cases_created`, `duplicate` | `devsecops.write` o `testing.execute` |

Titolo, descrizione e fase del caso si cambiano con le API generiche degli elementi.

Audit: `testing.setup`, `testing.folder.create|update|delete`, `testing.case.create|update|link|unlink`, `testing.cycle.create|update|plan|unplan`, `testing.run.start|finish|abort|bug`, `testing.settings.update|application`, `testing.junit`, `testing.alm_import.start|cancel|retry|rollback`.

Errori: `validation.testing.*` (testi in `web/src/i18n/{it,en}/errors-testing.ts`).

## Regressione per rischio (0151)

`RegressionCandidates` (`regression.go`) riceve dal chiamante cosa è cambiato (`devsecops.ChangesOf`: elementi con commit nella finestra della versione e file cambiati) e le applicazioni dipendenti (`architecture.Impact`, `dependents`, profondità 3, con i permessi della persona: senza la lettura dell'architettura il segnale manca). Un motivo per tipo e per caso (`RiskReason`, strutturato: il testo lo compone l'interfaccia; `Describe` è l'italiano per il modello):

| Tipo | Come | Punti |
|---|---|---|
| `changed` | relazione `verifies` dal caso a un elemento cambiato o al genitore (`parent_id`) di uno cambiato | 5 |
| `files` | il caso verifica elementi **non cambiati** i cui commit (`element_commit_files` ⋈ `element_commits`, qualunque servizio) hanno toccato un file cambiato adesso; il primo file è quello cambiato da più commit | 4 |
| `failed` | ultima esecuzione conclusa (`test_runs`, qualunque ciclo) `failed` o `blocked` negli ultimi 90 giorni | 3 |
| `bugs` | `verifies` verso bug in fase non `done`/`cancelled` | 2, +1 per bug fino a 4 |
| `dependent` | `ext_test_case.application_id` di un'applicazione dipendente | 2 al primo livello, poi 1 |
| `application` | `ext_test_case.application_id` dell'applicazione del ciclo; da solo non basta | 1 |

Esclusi i casi cancellati, obsoleti (`cancelled`), già nel ciclo o che la persona non legge; gli elementi citati nei motivi che non legge non compaiono. Al massimo `MaxRegression` = 40, per punteggio e chiave.

- **API** (`internal/api/testmgmt/testing_regression.go`, `testing.write`): il ciclo deve essere nativo (`validation.testing.imported`) e avere l'applicazione (`validation.testing.regression_application`). Il calcolo è in una transazione in sola lettura, la chiamata all'AI fuori, poi `SaveRegression` in un'altra transazione. La risposta ha anche `services` (finestra per servizio: `basis` `release|unreleased`, `commits`), `changed`, `files`, `dependents`, `ai`, `ai_ready`, `ai_error`.
- **Proposte:** `test_regression_proposals` (ciclo, caso, posizione, punteggio, `reasons` jsonb, `ai`, `ai_reason`, stato `proposed|accepted|discarded|superseded|failed`, `error`, autore). Una nuova richiesta della persona per lo stesso ciclo supera le aperte; le legge solo chi le ha create.
- **Decisione:** ogni caso accettato in una transazione sua con `AddItems` (un caso diventato obsoleto non ferma gli altri: `failed` con il motivo); poi `DecideRegression` e, per le proposte ordinate dall'AI, `ai.RegressionDecided`.
- **Interfaccia:** `pages/test/RegressionProposals.tsx` nella pagina del ciclo (aperto, a chi scrive), testi in `i18n/{it,en}/ai-regression.ts`.

## Interfaccia

- `/test`: piano dei test (`pages/test/TestPlanPage.tsx`), voce «Test» nella sezione Lavoro del menu.
- Pagina del caso: scheda «Passi» (`pages/test/CaseSection.tsx`).
- Pagina di story, epic, bug e requisiti: scheda «Test» con la copertura (`pages/test/CoverageBlock.tsx`), solo con il modulo acceso; nella story, con la funzione `test_cases` pronta e `testing.write`, i casi proposti dall'AI (`pages/test/AiCaseProposals.tsx`).
- Criteri di accettazione della story: campo di sistema `criteri_accettazione` del modulo work (testo in Markdown).
- `/test/cycles` (`CyclesPage.tsx`, con «Da eseguire»), `/test/cycles/$id` (`CyclePage.tsx`, con «Proponi la regressione»), `/test/runs/$id` (`RunPage.tsx`, il runner).
- Nella pagina del caso, «Esecuzioni» con la storia.
- `/settings/test` (`TestConfigPage.tsx`): strumento dei test, eccezioni per applicazione, spazio dei casi automatici, esempio `curl` per JUnit. Voce nell'indice della configurazione (obiettivo DevSecOps).
- Nella certificazione del rilascio l'origine `import` si legge «storico ALM».
- `/test/migration` (`MigrationPage.tsx`, solo per chi configura): nuova migrazione con anteprima e abbinamento delle persone, elenco con avanzamento (si aggiorna ogni 2 secondi mentre una migrazione gira), «Riesegui», «Annulla la migrazione» con conferma, «Passa l'applicazione a Regia».
- Allegati rimasti in ALM nella pagina del caso e nell'esecuzione (`AttachmentLinks`).

## Prove

- `go test -tags devtools ./internal/itest -run GestioneTest` (permessi, cartelle, versioni, conflitti, copertura, modulo spento; cicli, esecuzioni, bug dal passo, trigger dei difetti, certificazione e gate con il ciclo nativo; JUnit, file rimandato, strumento dei test per organizzazione e applicazione);
- `go test -tags devtools ./internal/itest -run Alm` (il connettore e il gate con l'origine `alm`);
- `go test -tags devtools ./internal/itest -run GestioneTestMigrazione` (migrazione completa contro il finto ALM, ripetizione, annullamento, certificazione con lo storico);
- `go test -tags devtools ./internal/itest -run GestioneTestRegressione` (regressione per rischio con e senza AI, decisioni, resa);
- `go test ./internal/modules/testmgmt`;
- `cd web && pnpm e2e e2e/delivery/test-management.spec.ts e2e/delivery/test-management-alm.spec.ts e2e/delivery/test-regression.spec.ts e2e/interface/language-settings.spec.ts`.
