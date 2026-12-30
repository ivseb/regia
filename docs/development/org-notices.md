# Avvisi dell'organizzazione

Quarta ondata della [configurazione delegata](delegated-configuration.md). Guida per chi usa: [Avvisi dell'organizzazione](../org-notices.md). Prima: [responsabili della configurazione](config-owners.md), [registro delle modifiche](config-log.md).

Regole del tipo «quando una richiesta di <processo> entra in <fase>, avvisa il gruppo X». Le scrive il responsabile del processo (non un tecnico); l'amministratore può sempre.

**Non riusa `notification_rules`** (migrazione 0001): quella tabella sono le scadenze delle notifiche regolamentari degli incidenti (`framework_versions`, `regulatory_notifications`). Qui la tabella è `org_notification_rules`.

## Dati: `org_notification_rules` (migrazione 0171)

| Colonna | Significato |
|---|---|
| `process_id` | il processo (FK su `process_definitions`, `on delete cascade`) |
| `event` | `phase_enter`, `created`, `approval_opened` (check) |
| `stage` | nome della fase. Obbligatorio per `phase_enter`, vuoto per `created`, facoltativo per `approval_opened` (vuoto = qualunque) |
| `when_expr` | condizione facoltativa nel linguaggio dei processi (sdlc.md §10); vuota = sempre |
| `recipients` | JSON, al massimo 20: `{kind: group\|member\|role\|body, id}` oppure `{kind: "role", key}` |
| `email` | oltre all'app, anche l'email (se `notify.EmailEnabled()`) |
| `message` | testo breve, 300 caratteri, nell'avviso |
| `enabled`, `created_by/at`, `updated_by/at` | |

RLS con `tenant_isolation` (`enable_tenant_rls`). Indice di lettura `(tenant_id, process_id, event) where enabled`.

I destinatari stanno in un JSON per leggerli con la stessa query della regola. L'esistenza si controlla quando si scrive; un riferimento che sparisce dopo non avvisa nessuno (le join non trovano nessuno).

## Eventi e dove sono agganciati

`engine.NotifyOrgRules(ctx, tx, actor, el, event, stage)` in `internal/engine/automation/org_notices.go`. Esce subito se l'elemento non ha un processo (`ProcessVersionID` nullo). Altrimenti **una query sola** (`process_versions` → `org_notification_rules`, per evento e fase) e niente altro se non ci sono regole.

| Evento | Aggancio |
|---|---|
| `phase_enter` | `transitions.go`, dopo le regole `enter:` e prima delle reazioni `OnTransition`; vale anche per i passaggi di sistema (esito di un'approvazione) |
| `created` | `process.go`, dopo che il processo è assegnato all'elemento e le regole `create` sono girate |
| `approval_opened` | `approval/approval.go`, in `create`, dopo l'audit `approval.open` (anche le approvazioni di soggetto, ma solo se l'elemento ha un processo); `stage` è la fase dell'approvazione |

Per ogni regola attiva: condizione (`ParseCondition` + `lazyFacts`, solo se c'è, una volta sola per transizione), poi si risolvono i destinatari (i ruoli con una query sola per regola) e si chiama `notify.Emit` con `Kind: notify.KindOrg`.

**Niente doppioni.** Le regole si ordinano `email desc, created_at`: la prima regola che raggiunge una persona le manda l'avviso, le successive la escludono (`Notice.Exclude`). Una persona riceve quindi un solo avviso per evento. L'avviso di fase che già ricevono chi segue la richiesta (`KindPhase`) è un'altra notifica e non viene tolto.

## Obbligatorietà rispetto alle preferenze

`notify.KindOrg = "org"` (file `notify/org.go`, si aggiunge a `Kinds`).

- `Emit` non filtra `KindOrg` con `muted_kinds`: chi ha silenziato tutto lo riceve in app.
- L'email dipende da `email_muted_kinds` come per gli altri tipi, e dal flag `Notice.NoEmail` (la regola senza email resta in app).
- `GetPrefs` dà sempre `in_app: true` e `mandatory: true` per `org`; `SetPrefs` ignora `in_app: false` per quel tipo, quindi `muted_kinds` non lo contiene mai.
- Restano le regole di sempre: l'autore non si avvisa, e chi non può leggere l'elemento (`canReadSQL`, riservatezza compresa) non riceve niente.
- Testo: `notify.org.<evento>` in italiano e inglese; il payload porta `event`, `stage`, `process`, `rule_id`, `message`. Le email usano il modello attuale.

## API

| Rotta | Chi | Cosa |
|---|---|---|
| `GET /api/v1/org-notification-rules?process=` | chi ha una delega sui processi (altrimenti 403) | `{items, processes, roles, bodies, email_available}`. Con `process` serve poterlo configurare. `processes` porta le fasi (versione in vigore, o ultima bozza), il tipo (per le condizioni) e `can_edit` |
| `POST /api/v1/org-notification-rules` | chi configura il processo | crea; 201 |
| `PUT /api/v1/org-notification-rules/{id}` | chi configura il processo della regola | sostituisce i campi; il processo non cambia |
| `DELETE /api/v1/org-notification-rules/{id}` | idem | 204 |

Il permesso è `CanConfigure(ctx, tx, actor, "processes", "process", <chiave>)` (via `requireProcess`): `tenant.admin`, `process.admin`, responsabile dell'area o del processo. Un responsabile di un altro processo riceve 403 (anche se la regola esiste); chi non ha deleghe riceve 403 su tutto. Validazione (422, codici `validation.org_notices.*`): evento, fase che esiste nel processo, condizione leggibile, 1–20 destinatari che esistono, testo fino a 300 caratteri.

## Audit

Azioni `notification_rule.create`, `.update`, `.delete` (entità `notification_rule`, id della regola), area `processes` (`audit.AreaOf`, prefisso `notification_rule`). Il payload ha `key` (chiave del processo, così lo trova «Ultime modifiche qui» del processo), `process_id`, `before` e `after` con tutti i campi (evento, fase, condizione, destinatari come identificativi, email, testo, attiva). Nel registro solo identificativi, non nomi. Etichette in `web/src/i18n/{it,en}/settings-log-*.ts`.

## Interfaccia

- `pages/admin/OrgNotices.tsx`: `AvvisiRules` (elenco, modulo, spegni, cancella con conferma), `RuleSentence` (la frase), `AvvisiProcesso` (scheda «Avvisi» di `Processes.tsx`) e `AvvisiOrganizzazione` (pagina `/settings/notices`, con «Ultime modifiche qui»: l'area intera a chi gestisce tutti i processi, altrimenti uno per processo suo).
- Selettore unico: `EntitySelect` per gruppi e persone, `OptionSelect` per evento, fase, tipo, ruolo, organo e processo. La condizione usa `ConditionBuilder`.
- Preferenze (nel profilo, `pages/auth/NotificationPreferences.tsx`, gruppo «Per conoscenza»): la riga «Avvisi dell'organizzazione» mostra «In app: sempre (lo decide l'organizzazione)» e la sola scelta dell'email.
- Indice delle Impostazioni (`configHub/configIndex.ts`, id `avvisiOrg`, `areas: ["processes"]`) e domanda «Avvisare un gruppo quando una richiesta entra in una fase» (`configHub/questions.ts`, che ora accetta anche `areas`).
- Testi: `settings-org-notices.ts`, `casa-org-notices.ts`, `errors-avvisi-org.ts`.

## Test

- `internal/itest/collab_organization_notices_test.go`: il responsabile crea la regola; il gruppo riceve l'avviso (non l'autore, non chi non legge la richiesta riservata); chi ha silenziato tutto lo riceve in app e non per email; il responsabile di un altro processo ottiene 403; validazione; eventi «nasce» e «si apre un'approvazione»; regola spenta; audit con prima e dopo; «Ultime modifiche».
- `web/e2e/settings/organization-notices.spec.ts`: scheda del processo, pagina d'insieme, modifica, cancellazione, preferenze, telefono a 375 px.

## Lacune note

- Il **modello dei testi delle email** resta quello attuale: l'email di un avviso dell'organizzazione ha la frase dell'avviso, senza un modello suo.
- Un solo processo per regola. Non c'è «tutti i processi» né una regola per tipo di elemento.
- Nessun evento «esce da una fase», «cambia un campo» o «scade una data»: gli eventi sono tre, scelti per essere sicuri. Per il resto restano le automazioni dei processi.
- I destinatari sono un JSON: un gruppo cancellato non si segnala nella regola, semplicemente non avvisa nessuno.
- La condizione gira sui fatti della richiesta in quel momento (stessi dati di `applies_when`).
- La scheda del processo non si apre con un indirizzo (`?vista=`): si sceglie dal selettore delle schede.
