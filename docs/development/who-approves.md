# Chi approva

Configurazione delegata, seconda ondata: gli iter di approvazione (`approval_policies`) si leggono e si modificano da una vista unica, senza sintassi da tecnici, da chi amministra l'area. Guida per l'utente: [Approvazioni](../approvals.md).

## Modello

La politica resta quella del motore (`internal/engine/approval/approval.go`, `Policy`): esiti `approve`/`reject`/`defer` → fase di arrivo, regole in ordine (vince la prima vera), condizioni `amount_lte`/`amount_gt` (centesimi), `driver`, `risk_lte`/`risk_gt`, passi in sequenza con approvatori in parallelo (`role`, `body` = tipo di organo, `member`).

**Schema** (`migrations/0000_baseline.sql`):
- `approval_policies.version` (parte da 1), `updated_at`, `updated_by`;
- `approval_policy_versions (tenant_id, policy_id, version, name, rules, created_by, created_at, replaced_by, replaced_at)`, con RLS: una riga per ogni versione sostituita, scritta al salvataggio successivo (il «prima»; servirà al ripristino);
- `approval_requests.policy_version`: la versione in vigore all'apertura (nulla per le richieste di prima).

**Richieste aperte con le regole di prima.** `create` scrive `policy_version`; `Decide`, alla chiusura, legge gli esiti con `requestRules` (`policies.go`): dalla riga di `approval_policy_versions` della versione della richiesta se la politica è cambiata, altrimenti dalla politica attuale. Budget, trasferimenti, rischi, deroghe, vulnerabilità, gate e progetti chiudono con la reazione del modulo (`OnClose`) e non leggono gli esiti; i passi di una richiesta sono già scritti all'apertura (`approval_steps`).

Le pagine dei moduli che riscrivono una politica con le loro rotte (accettazione dei rischi, deroghe ai requisiti, eccezioni sulle vulnerabilità, approvatori dei gate) chiamano `approval.RecordStageVersion` prima di scrivere: storico completo e versione aumentata anche da lì.

## Firme delle fasi di progetto

In **Configurazione → Progetto → Chi approva** il collegamento al cancello apre la politica del progetto. In modifica, «Aggiungi una regola per fase» prepara una riga in testa alla bozza copiando i firmatari del caso generale. Scegli i firmatari, riordina le eccezioni e verifica l’anteprima prima di pubblicare. Una sola regola viene applicata, la prima che corrisponde. L’ultima resta senza condizioni.

Il campo `plan_phase` identifica la fase al momento della creazione o, per i piani già presenti, al momento dell’aggiornamento. Alla prima rinomina Regia conserva il nome originario in `plan_phases.gate_context`. Per una fase personalizzata si può inserire il nome originale nel costruttore. Lo stato del progetto continua a essere disponibile separatamente. La deroga segue le firme della stessa fase e mantiene i vincoli del piano documentale.

**Nessuna firma.** `Rule.automatic` dice che la regola non chiede firme. `checkAutomatic` (`policies_check.go`) la accetta solo per l'area `project_gate` e solo senza passi; senza quel segno una regola vuota resta l'errore `no_steps`, così nessuno toglie le firme per distrazione. Il motore non apre nessuna richiesta: legge la scelta con `Service.Automatic` il modulo dei progetti, che apre il cancello quando i documenti sono a posto ([cancelli di fase](projects.md#cancelli-senza-firma)). L'anteprima descrive il passaggio con `signature_dropped` e `signature_required`.

Il campo `change_authorized` riguarda il Deployment. Richiede un progetto con una sola domanda, un unico change autorizzato collegato, senza condizioni aperte, e un solo rilascio pianificato su un ambiente censito come produzione, con data valida o finestra ancora aperta. In caso di ambiguità vale il percorso ordinario. La configurazione può riutilizzare l’autorizzazione per richiedere soltanto la conferma operativa. Resta necessario completare il cancello. L’autorizzazione del rilascio è verificata dal relativo processo.

Le politiche esistenti restano valide senza interventi. L’anteprima del piano e l’apertura della richiesta risolvono i dati della fase sul server. L’invio li rilegge e registra la versione della politica. Cambiare la regola lascia invariate le richieste in corso. Per ripristinare il comportamento precedente si può ripubblicare la versione dallo storico di «Chi approva».

### Continuità e verifica indipendente

Per coprire un’assenza si può assegnare il passo a un gruppo con almeno due persone abilitate e scegliere «Ne basta uno». Entrambe possono firmare da subito. Per una supplenza limitata a certe date resta disponibile la delega a tempo. Nel dettaglio delle firme il piano segnala quando resta una sola persona disponibile.

Per distinguere la consegna tecnica dalla sua verifica si possono configurare due passi nella regola della fase.

1. Il gruppo di realizzazione attesta il lavoro con una firma.
2. Un gruppo tecnico distinto, con «Verifica indipendente» attiva, verifica il risultato con una firma.

La verifica è un’opzione del passo di una fase di progetto (`independent`). Richiede la modalità `any`, con persone, gruppi o incarichi. Gli organi collegiali seguono le proprie regole. La selezione esclude il richiedente e tiene conto di chi ha già firmato. In un passo indipendente successivo a quello di realizzazione sono esclusi anche i titolari del primo passo rilevati all’invio. Sono esclusi gli assegnatari e chi ha registrato ore sui work package della fase, sulle attività di piano e sugli epic collegati al work package o al suo impatto, inclusi i discendenti. La sola appartenenza a un team non indica che una persona abbia lavorato su quel progetto.

Il motore salva le esclusioni all’invio e ricontrolla i contributi alla firma, inclusi quelli di chi opera per delega. La verifica dipende dalle assegnazioni e dalle ore registrate in Regia. Per i passi preesistenti `review_exclusions` rimane nullo. L’amministratore può sempre decidere d’ufficio con motivazione e traccia della decisione.

### Modalità e controlli dell’organizzazione

`approval.Step.Mode` ammette `all` e `any`. Se manca, il motore usa `all`. In `any` una decisione valida chiude il passo. In `all` verifica anche gli approvatori ancora in attesa. Rifiuto e rinvio non attendono gli altri assensi. Gli organi deliberano secondo le regole della seduta. In `coverage.go`, `Route.Entries` espone l’ordine dei destinatari, i nomi risolti, le supplenze, le esclusioni e l’eventuale quorum. `Gap` segnala la carenza di copertura.

`GET /api/v1/admin/responsibilities` alimenta **Copertura e responsabilità** nelle schede Ruoli e Gruppi. Per le regole, `POST` usa `action=rules`, `rules` e una nota. `rbac.Governance` legge `responsibility_rules` per l’organizzazione corrente. Senza configurazione i flag sono falsi.

| Flag | Controllo |
|---|---|
| `mandates` | Permessi espliciti su pianificazione globale, configurazione DevSecOps e amministrazione requisiti |
| `coverage` | Destinatari fissi alla pubblicazione, indipendenza e quorum all’invio |
| `independent_reviews`, `independent_bia`, `controlled_docs` | Separazione degli attori per valutazioni, versione della BIA e documenti controllati |
| `benefits` | Invio delle nuove misure allo sponsor tramite `value_review` |
| `config_reason` | Motivazione delle pubblicazioni amministrative dirette sensibili |

Il riesame di un intervento da parte di un altro amministratore (`action=review`) è successivo. Admin mantiene piena operatività. Verifica sia regole disattivate sia regole attive con `internal/itest/projects_planning_mandate_test.go` e `internal/itest/approvals_all_or_any_test.go`. Per l’operatore vedi [Chi fa cosa](../who-does-what.md).

## Motore

`internal/engine/approval/policies.go`:
- **Area** (`classify`): `@budget` → `budget`, `@budget_transfer` → `budget_transfer`, `@risk_acceptance` → `risk_acceptance`, `@exception` → `exception`, `@vuln_exception` → `vuln_exception`, `@gate_override` → `gate_override`; tipo `project` con stage «Cancello di fase»/«Change request» → `project_gate`/`change_request`; tipo `page` → `kb_document`; il resto → `process`. Per `process` e `kb_document` il «dove» sono i processi non archiviati del tipo (versione in vigore) che hanno una fase con il nome dello stage.
- **Soglie** (`thresholds`): `amount` per budget, trasferimenti e processi del cui tipo un modulo fornisce i fatti (`Service.Facts`, oggi le richieste); `risk` per rischi, deroghe e vulnerabilità; `none` (nessuna soglia numerica, sono possibili regole condizionali) per gate, progetti e processi senza fatti; `any` per uno stage `@` sconosciuto. `needs_steps` è falso solo per budget e trasferimenti (una soglia senza passi = nessuna approvazione).
- **Permessi**: `AdminPerm`/`CanAdminister` di `admin.go` (processi `process.admin`, budget `finance.write`, rischi `risk.admin`, vulnerabilità e gate `devsecops.admin`, deroghe ai requisiti `requirements.admin`, documenti solo `tenant.admin`, sempre anche `tenant.admin`). Leggere chiede `element.read`. «Lo gestisce» (`managed_by`): i ruoli che concedono il permesso d'area (quelli con `*` se nessuno lo concede o serve `tenant.admin`) e i gruppi che hanno uno di quei ruoli; i responsabili veri arrivano nella terza ondata.
- **Validazione** (`policies_check.go`, codici `validation.who_approves.*`): da 1 a 20 soglie; un solo approvatore per voce (`approver_choice`); ruoli assegnabili sugli elementi (`roles` con `object` negli ambiti, `role_unknown`), organi non archiviati (`body_unknown`), persone attive (`member_unknown`); soglie del tipo giusto (`threshold_kind`), non vuote (`threshold_empty`), raggiungibili (`threshold_order`: una soglia già coperta da quelle prima non scatta mai) e che coprono tutti i valori (`uncovered`; per i processi serve una soglia senza limiti, perché l'importo può mancare); niente soglie dove non si usano (`no_thresholds`); almeno un passo dove serve (`no_steps`), al massimo 10 passi e 10 approvatori per passo; esiti che sono fasi dei processi del tipo (`outcome_phase`).
- **Anteprima** (`PreviewPolicy`): cambiamenti strutturati `{code, params}`: `rule_added`, `rule_removed` (`when`, `steps`), `threshold_changed` (`before`, `after`, eventuali `steps_before`/`steps_after`), `steps_changed` (`when`, `steps_before`, `steps_after`), `outcome_changed` (`outcome`, `before`, `after`), `open_requests` (`count`: le approvazioni in attesa con la politica, che restano con le regole di prima), `none`. I passi arrivano come elenchi di nomi leggibili; le soglie si appaiano prima per condizione uguale, poi in ordine. L'interfaccia scrive le frasi in it/en (`web/src/pages/whoApproves/model.ts`, `changeText`).
- **Salvataggio** (`SavePolicy`): blocca la riga, controlla permesso e versione (`ErrPolicyChanged`, 409), valida, copia il «prima» nello storico, `version+1`, scrive le regole e l'audit `approval.policy.update` con `before` e `after` completi (nome e regole) e i numeri di versione.
- **Creazione** (`CreateStagePolicy`): accettazione dei rischi, deroghe ai requisiti, eccezioni sulle vulnerabilità e deroghe ai gate nascono alla prima modifica (prima non esiste la riga); stesso audit con `before: null`.

## API

`internal/api/approvals/approval_policies.go`:

| Rotta | Risposta |
|---|---|
| `GET /api/v1/approval-policies[?process=<chiave>\|stage=<stage>\|area=<area>]` | `{items: [riassunto]}` |
| `GET /api/v1/approval-policies/approvers` | `{roles: [{key, name}], bodies: [{key, name}]}` (le persone si cercano con `GET /api/v1/members?q=`) |
| `POST /api/v1/approval-policies` `{stage, rules}` | dettaglio della politica creata |
| `GET /api/v1/approval-policies/{id}` | dettaglio |
| `GET /api/v1/approval-policies/{id}/history` | `{items: [{version, current, by, at, replaced_by, replaced_at, rules}]}`, dalla più recente |
| `POST /api/v1/approval-policies/{id}/preview` `{rules}` | `{changes, open_requests, version}` |
| `PUT /api/v1/approval-policies/{id}` `{version, rules}` | dettaglio; 409 `approval.policy_changed` se la versione è cambiata |

Riassunto: `id, name, stage, type, area, processes [{key, name, phase}], thresholds, needs_steps, has_outcomes, version, updated_at, updated_by, can_edit, perm, managed_by [{kind, name}], open_requests`. Dettaglio: in più `rules` (la `Policy`), `names` (`"role:<chiave>"`, `"body:<tipo>"`, `"member:<id>"` → nome) e `phases` (fasi dei processi del tipo, per gli esiti). L'editor dei processi riceve anche l'`id` delle politiche (`ProcessMeta.policies`) per il link.

Le rotte dei moduli (`PUT /api/v1/risk-config/acceptance-policy`, `/requirement-config/exception-policy`, `/devsecops/vuln/config/exception-policy`, `/devsecops/gate/approvers`) restano e conservano la versione di prima.

## Interfaccia

`web/src/pages/whoApproves/WhoApproves.tsx` (API in `web/src/api/whoApprovesApi.ts`, testi in `i18n/*/whoApproves.ts`, funzioni pure in `model.ts`): `<ChiApprova process=… | stage=… | area=… levels? canCreate? onSaved? focus?>`. In lettura una tabella «Quando / Chi approva, in ordine» con i passi come etichette; «Modifica» apre i selettori (ruoli e organi per nome in un menu, «Una persona precisa…» apre la ricerca delle persone), la bozza resta nella sessione del browser (`useBozza`), «Cosa cambia se pubblichi» chiama l'anteprima, «Versioni precedenti» lo storico, «Opzioni avanzate» (chiuso) il testo dei passi. Sotto i 768 px le righe della tabella vanno a capo.

Dove si usa: scheda «Chi approva» di `Processes.tsx` (`?vista=chi-approva&politica=<id>`, link da `processEditor/Editor.tsx`), struttura della finanza (`Finance.tsx`), impostazioni dello spazio (`Knowledge.tsx`), `RiskConfig.tsx`, `RequirementsConfig.tsx` (livelli di rischio come nomi delle soglie), `VulnerabilityConfig.tsx` (gravità) e `GateConfig.tsx`. In «Cosa vuoi fare?» la domanda «Decidere chi approva il budget e i trasferimenti».

## Test

- `internal/itest/approvals_who_approves_test.go` (`go test -tags devtools -run ChiApprova ./internal/itest/`): elenco con il «dove», errori di validazione, anteprima con le approvazioni aperte, salvataggio con versione, storico e audit, 409, una richiesta aperta prima della modifica che chiude con gli esiti di prima, permessi d'area, creazione dell'accettazione dei rischi.
- `web/test/who-approves.test.ts`: etichette delle soglie, «Aggiungi una soglia», frasi dell'anteprima.
- `web/e2e/demand/who-approves.spec.ts`: budget modificato da chi gestisce la finanza (anteprima, storico, ritorno com'era), scheda del processo, sola lettura, documenti e gate, telefono.
