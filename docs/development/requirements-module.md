# Requisiti, deroghe e copertura (modulo `requirements`)

Il modulo tiene i requisiti di una richiesta, di un progetto e di ogni applicazione toccata: da dove nascono (valutazioni, questionari, cataloghi, a mano), la matrice requisito × impatto con lo stato di ogni cella, la verifica con evidenze e firma, le deroghe con rischio residuo e scadenza, e il controllo che il gate di rilascio legge. Serve a chi realizza e verifica i requisiti, a chi amministra i cataloghi e a chi sviluppa i moduli che ne leggono la copertura. Le rotte e i corpi delle richieste, con esempi, sono già in [requirements.md](requirements.md); qui c'è la mappa del codice e le regole. Scadenze e classi di deroga stanno in [deadlines.md](deadlines.md); la verifica dai test di sicurezza in [security-tests.md](security-tests.md).

## Codice
- Pacchetto `internal/modules/requirements` (`Register(eng, approvals)`):
  - `requirements.go`: costanti (tipi, ruoli, stadi), registrazione di fatti, controllo `requisiti_rilascio`, azioni di processo, reazione alla conclusione delle valutazioni;
  - `requirement.go`: il requisito (vista, creazione a mano, criterio), celle («pronta per la verifica», verifica con firma), inbox dei verificatori;
  - `coverage.go`: stato calcolato di ogni cella, riepilogo (`Summary`), `Coverage`, il controllo del gate (`releaseGuard`), matrice;
  - `matrix_page.go`: matrice a pagine, calcolata in SQL a livello di requisito;
  - `catalog.go`: cataloghi versionati, baseline decise da una condizione, applicazione delle baseline;
  - `exception.go`: deroghe, impostazioni (`Settings`, livelli di rischio), politica di approvazione `@exception`, rinnovi;
  - `evidence.go`: verifica automatica da un rilascio della pipeline (`PipelineEvidence`);
  - `verify_sectest.go`: verifica in blocco dall'esito di un test di sicurezza;
  - `bulk.go`: «Accetta» e «Realizzato» in blocco;
  - `provision.go`: formato `regia.requirements/v1` per esportare, importare e preparare la configurazione;
  - `starter/`: processi `requirement_standard` ed `exception_standard` e il pacchetto `requisiti_standard`.
- Rotte in `internal/api/requirements/requirements.go`: `GET /api/v1/requirements/inbox`; `GET|POST /elements/{ref}/requirements` (anche `.csv`, `/baseline`); `GET|PATCH /requirements/{ref}`; `POST /requirements/{ref}/cells/{impact}/ready` e `/verify`; `POST /requirements/{ref}/exceptions`, `GET|PATCH /exceptions/{ref}`; `GET /release-gate` (permesso `release.read`); `/requirement-config` con impostazioni, politica, cataloghi, anteprima, esporta e importa. Le rotte di verifica in blocco e delle azioni in blocco sono descritte in [requirements.md](requirements.md).
- Migrazioni: `0020_requisiti.sql` (tabelle), `0035_gate_rilascio.sql` (gate), `0075_requisiti_da_questionari.sql`, `0310_dossier_e_requisiti_su_progetto.sql`, `0332_test_sicurezza.sql`, `0335_classi_di_deroga.sql`, `0350_responsabile_requisiti.sql`.
- Web: `web/src/pages/grc/Requirements.tsx` (matrice, scheda), `RequirementsConfig.tsx`, `RequirementPicker.tsx`; client `web/src/api/requirementsApi.ts`; rotte `/requirements` e `/settings/requirements`. Testi: `web/src/i18n/{it,en}/settings-requirements-rules.ts`, `governance-requirements-questionnaires.ts`, `work-requirements.ts`.
- Job: `regia serve` esegue `RunExpiry` ogni ora (chiude le deroghe scadute).

## Modello
- **Requisito:** elemento di tipo `requirement` con estensione `ext_requirement`, nello spazio `DEM`. Ambito `project` (condiviso da tutti gli impatti) o `application` (un impatto). Origine: prescrizione, catalogo, manuale, questionario. Criterio di verifica: `manual`, `evidence` (con una chiave di controllo), `pentest`, `audit`.
- **Stadi del requisito:** `proposed`, `accepted`, `implementing`, `to_verify`, `verified`, `waived`, `not_applicable` (processo `requirement_standard`: Proposto, Accettato, In realizzazione, Da verificare, Verificato, In deroga, Non applicabile).
- **Cella:** il requisito su un impatto (un'applicazione della richiesta) o su un work package del progetto. Stati calcolati: `proposed`, `open`, `to_verify`, `verified`, `waived`, `not_applicable`.
- **Verifica:** `requirement_verifications`, firmata (sha256), con esito `verified` o `rejected`, note, link, allegati, elemento di evidenza; metodo `manual` o `automatic` con il raccoglitore.
- **Deroga:** elemento `exception` con estensione `ext_exception` (stadi `draft`, `submitted`, `approved`, `rejected`, `expired`, `revoked`; processo `exception_standard`), rischio residuo, scadenza, misure compensative, numero di rinnovi, classe (`waiver_classes`).
- **Configurazione:** `requirement_catalogs` (versionati), `requirement_settings` (livelli di rischio, durata massima, preavviso, origine del responsabile), politica di approvazione `@exception`, `review_requirement_proposals` (requisiti proposti durante la compilazione di un questionario).
- **Ruoli sull'elemento:** `requirement_owner` (accetta e realizza), `requirement_verifier` (verifica), `exception_requester` (chi chiede una deroga, che non la approva).
- **Permessi:** `requirements.admin` per cataloghi, impostazioni e politica (lo ha chi ha `process.admin`); `release.read` per il gate; il resto passa dai permessi degli elementi e dai ruoli sul requisito.
- **Fatti** per condizioni e cancelli (su richiesta, impatto, progetto, work package): `requirements`, `open_requirements`, `requirements_to_verify`, `verified_requirements`, `waived_requirements`, `expired_waivers`, `release_ready`. Sul requisito: `stage`, `scope`, `origin`, `category`, `verification`. Sulla deroga: `risk`, `risk_score`, `due_date`, `days_to_due`, `ratification_denied`.
- **Azioni di processo:** `requirement_stage`, `apply_baseline`, `sync_requirements`, `exception_stage`. Controllo del gate `requisiti_rilascio`.

## Regole
- **Nascita dei requisiti:** dalle prescrizioni accettate di una valutazione, dalle regole `requirement` dei questionari (una per valutazione e chiave di regola, senza duplicati), dalle baseline di un catalogo (decise da una condizione sui fatti dell'impatto o della richiesta) o a mano. Un requisito di progetto va sulla richiesta o sul progetto, uno di applicazione sull'impatto o sul work package; il work package deve essere del progetto e l'impatto della richiesta.
- **Stato di una cella:** `not_applicable` se il requisito o la cella non si applicano; `verified` se verificata; `waived` solo se la deroga è approvata e non scaduta; `to_verify` se segnata pronta; `proposed` se il requisito è ancora proposto; altrimenti `open`. Una deroga scaduta conta come aperta già prima che il job la chiuda. Per una richiesta lo stato del requisito è quello della sua cella peggiore.
- **Gate di rilascio:** il controllo `requisiti_rilascio` passa solo se tutti i requisiti applicabili dell'impatto sono verificati o coperti da una deroga valida; il messaggio elenca quelli che mancano.
- **Verifica:** la fa chi ha il ruolo `requirement_verifier` (o l'amministratore d'ufficio); ogni verifica è firmata e finisce nell'audit. La verifica da evidenza avviene da sola quando il DevSecOps riceve un rilascio dell'applicazione con il controllo superato in modalità blocco, con metodo `automatic`.
- **Deroga:**
  - le deroghe devono essere configurate nell'organizzazione (livelli di rischio da 2 a 10, in ordine crescente di punteggio 0-100; durata massima 1-1095 giorni; preavviso 0-120);
  - la scadenza è futura e non oltre la durata massima; il livello di rischio deve essere tra quelli configurati; le misure compensative hanno un limite di lunghezza;
  - almeno una cella da coprire, e solo celle del requisito; una cella già coperta o verificata non si ricopre;
  - si modifica solo in bozza; chiedere l'approvazione apre la richiesta con la politica `@exception` (da 1 a 20 regole, solo soglie `risk_lte` e `risk_gt`, ogni regola con passi e approvatori);
  - chi chiede non approva (`SeparateRequester`);
  - da approvata, la deroga copre le celle; a scadenza o revoca le celle tornano da realizzare e chi segue il requisito riceve la notifica;
  - il rinnovo è consentito per una deroga in vigore o scaduta da poco, entro i rinnovi ammessi dalla classe e senza un altro rinnovo in corso (finestra in [deadlines.md](deadlines.md)).
- **Matrice a pagine:** per richieste grandi si calcola in SQL a livello di requisito; il riepilogo riguarda sempre tutta la matrice, la pagina solo le righe richieste.
- **Configurazione:** l'importazione accetta il formato `regia.requirements/v1`, con la pubblicazione facoltativa; un catalogo si modifica in bozza e si pubblica.
- **Azioni in blocco:** ogni riga passa gli stessi controlli dell'azione singola, le altre restano ferme con il motivo; `dry_run` mostra senza scrivere.

## Prove
- Integrazione: `internal/itest/requirements_test.go`, `requirements_project_test.go`, `requirements_questionnaires_test.go`, `governance_waivers_uniform_test.go`, `testmgmt_security_test.go` (verifica da test).
- Browser: `web/e2e/demand/requirements.spec.ts`, `requirements-questionnaires.spec.ts`, `web/e2e/governance/waivers.spec.ts`.
