# Revisione degli accessi: campagne, conti delle applicazioni, scadenze

La guida per chi la usa è in [docs/revisione-accessi.md](../revisione-accessi.md). Il codice nuovo sta qui:
- **Migrazioni:** `0140_scadenze_accessi.sql`, `0141_revisione_accessi.sql`.
- **Regole:** `internal/modules/access` (campagne, voci, conti, giro periodico, evidenza).
- **Revoche e scadenze:** `internal/platform/admin/review.go`, `expiry.go`.
- **Permessi:** `internal/platform/rbac/access.go`; nomi inglesi in `i18n/names_en_accessi.go`.
- **Notifiche:** `internal/engine/notify/access.go` (tipo `access`, senza elemento).
- **HTTP:** `internal/api/access.go`. Il giro periodico parte in `cmd/regia/serve.go` (ogni 15 minuti).
- **Interfaccia:** `web/src/pages/access/`, `web/src/accessApi.ts`, aree i18n `accessi`, `errors-accessi`, `casa-accessi`.

## Dati

**0140, scadenze:**
- `members.access_until` c'era già, ed era già applicata da `account_memberships` e `api_token_use`. Ora si imposta.
- Colonne nuove: `access_until_set_by` e `access_until_reminded_at`.
- `role_assignments` e `group_members` hanno `expires_at`, `expiry_set_by` ed `expiry_reminded_at`.
- I permessi effettivi non filtrano `expires_at`: ruoli e appartenenze scaduti li **toglie il giro periodico**. La granularità è quella del giro, 15 minuti.

**0141, revisione:**
- `access_campaigns`:
  - `kind`: regia | applications;
  - `status`: draft → open → closed;
  - `scope` (jsonb): parti, filtri di ruoli e gruppi, applicazioni, controlli;
  - `reviewers` (jsonb): `group:<id>`, `role:<id>`, `app:<id>` o `externals` → membro;
  - `undecided`: keep | revoke;
  - `evidence` (jsonb) ed `evidence_note`;
  - `overdue_noticed_on`.
- `access_review_items`, le voci fotografate al lancio:
  - `kind`: role, group, group_role, membership, app_role;
  - riferimenti (`member_id`, `group_id`, `role_id`, `assignment_id` senza vincolo, `application_id`, `account_id`, `app_role`);
  - etichette e `snapshot`, che restano anche se l'oggetto sparisce;
  - `reviewer_id`;
  - `decision`: pending | keep | revoke, con `auto_decided`;
  - `outcome`, `outcome_code` (motivo stabile, tradotto dall'interfaccia) e `outcome_note`.
- `app_accounts`: un conto per applicazione e `lower(account_key)`, con `roles text[]`, `member_id` (per email) e `status` active | removed.
- `app_account_imports` e `app_account_events`: lo storico (added, removed, reappeared, roles_added, roles_removed, revoke_requested, revoke_verified, revoke_done).

## Esiti di una revoca (`applyRevoke`)

| voce | azione | esito |
| --- | --- | --- |
| role, group_role | `admin.RevokeAssignment` | applied |
| group | `admin.RemoveFromGroup`; se il gruppo è destinazione di una mappatura dell'IdP, nessuna azione | applied / idp_todo |
| membership | `admin.SuspendForReview` (sospensione unica, fonte admin) | applied |
| app_role | evento `revoke_requested` | app_requested |

- Le funzioni di `admin/review.go` lavorano in un punto di salvataggio della transazione del chiamante, con `canGrant`, `canGrantGroups`, `canActOn` ed `ensureAdmin` come le azioni da interfaccia.
- Gli errori diventano esiti:
  - `admin.escalation` e `admin.self` → `to_apply`;
  - `access.gone` → `gone`;
  - gli altri, per esempio `admin.last_admin`, → `failed`.
- Una voce sulla persona che agisce è sempre `to_apply` con `access.self_review`: nessuno si toglie un accesso dentro una revisione.
- `Apply`, solo per chi gestisce la campagna, riprova `to_apply` e `failed` con i propri permessi.
- `Resolve`, per chi gestisce o per il revisore della voce, chiude `idp_todo` → `idp_done` e `app_requested` → `manual_done` con una nota.
- La decisione si cambia finché l'esito è `none`, `to_apply` o `failed`.

## Lancio, revisori, chiusura

- **Lancio:** `snapshotRegia` e `snapshotApps` leggono le voci.
  - Gli esterni sono i membri attivi o invitati senza ruoli diretti di tenant e senza ruoli da gruppi non di sistema.
  - Un'applicazione senza conti attivi blocca il lancio: `validation.access.no_accounts`.
- **Revisore (`pickReviewer`):** si prende il primo di questi che sia attivo e non sia la persona della voce:
  1. i revisori scelti per le chiavi della voce;
  2. il responsabile del team owner, per le applicazioni;
  3. il predefinito;
  4. chi lancia.

  Senza candidati la voce resta senza revisore.
- **Chiusura:** le voci pending prendono la decisione `undecided`. Se è revoke si applicano con i permessi di chi chiude.
- **Evidenza (`recordEvidence`):** `grc.RecordAutomatic` in un punto di salvataggio.
  - Collettore `iam.access_review`; `external_ref` `access-campaign:<id>` oppure `access-campaign:<id>:<app>`.
  - `Application` = chiave dell'applicazione.
  - Validità `evidence_valid_days`, 365 di default.
  - URL `REGIA_BASE_URL/configurazione/revisioni-accessi/<n>`.
  - Controlli: `scope.controls` più gli iscritti al collettore.
  - Senza conformità configurata la chiusura va avanti: `evidence_note` dice perché manca l'evidenza.

## Import dei conti

- **Ingresso:** `ImportAccounts` riceve JSON `{mode, accounts}`, un CSV nel corpo (`text/csv`) o un file `file` in multipart.
- **CSV:** `ParseCSV` accetta intestazioni italiane o inglesi (`headerAliases`) e separatore `;` o `,`. Le righe scartate tornano in `errors` con il motivo.
- **Righe ripetute** con lo stesso conto si uniscono.
- **Modalità full:**
  - i conti attivi assenti diventano `removed`;
  - un full vuoto è rifiutato (`validation.access.import_empty`).
- **Revoche verificate:** dopo l'import le voci `app_requested` dell'applicazione diventano `app_verified` (codice `import`) se il conto è rimosso o non ha più il ruolo.
- **Limiti:** 50.000 conti e 20 MB.

## Giro periodico (`RunTenant`)

1. **`expire`** toglie ruoli e appartenenze con `expires_at <= now()`, in un punto di salvataggio che si annulla se non resterebbero amministratori attivi.
   - Registra l'audit `access.expired` e avvisa `expiry_set_by`.
   - Nei gruppi governati dall'IdP la scadenza si cancella.
2. **`expiryNotices`** avvisa, una volta, sette giorni prima: la persona e chi ha impostato la scadenza.
3. **`resolveIdP`:** `idp_todo` → `idp_done` (codice `idp_verified`) quando la persona non è più nel gruppo.
4. **`reminders`:**
   - un promemoria per revisore e campagna ogni `reminder_days`, oppure ogni giorno a 0-2 giorni dalla scadenza;
   - una volta, `review_overdue` a chi ha lanciato e a chi ha creato la campagna.

## Permessi e API

Le letture ammettono anche i token API; tutte le modifiche vogliono una sessione, tranne l'import dei conti.

| percorso | chi |
| --- | --- |
| `PUT /api/v1/admin/members/{id}/expiry`, `PUT /admin/role-assignments/{id}/expiry`, `PUT /admin/groups/{id}/members/{member}/expiry` | tenant.admin, sessione; escalation come per dare l'accesso; `admin.no_lasting_admin` |
| `GET /api/v1/admin/expiring?days=` | tenant.admin |
| `GET/POST /api/v1/access-reviews`, `PATCH/DELETE/launch/close/reassign/apply` | `access.review` (lettura anche con `audit.read`) |
| `GET /api/v1/access-reviews/{ref}/items`, `POST …/decide`, `POST …/resolve`, `GET /access-reviews/mine` | revisore della voce o `access.review` |
| `GET /api/v1/access-reviews/{ref}/export.csv` | come le voci |
| `GET /api/v1/access/applications`, `…/{app}/accounts`, `…/{app}/history` | `access.review`, `audit.read`, `access.import` o responsabile del team owner |
| `POST /api/v1/access/applications/{app}/accounts` | `access.review` o `access.import` (anche token API) |

Il ruolo di sistema «Responsabile degli accessi» (`access_manager`) ha `element.read` e `access.review`. Le campagne non in bozza e le loro voci le vedono anche l'auditor (`audit.read`) e la conformità (`grc.read`, `grc.admin`), in sola lettura (`CanSeeCampaigns`); i conti delle applicazioni restano a `access.review` e `audit.read` (`canAudit`). L'elenco dice `can_see_all` ([Chi fa cosa](chi-fa-cosa.md)). Arriva ai tenant esistenti con `regia tenant provision`, lanciato dal deploy.

## Test

- **Go:**
  - `internal/itest/revisione_accessi_test.go`: `TestScadenzeAccessi`, `TestRevisioneAccessiRegia`, `TestRevisioneAccessiApplicazioni`;
  - il giro si lancia con `Server.Access().RunOnce`.
- **e2e:**
  - `web/e2e/accessi/revisione-accessi.spec.ts`;
  - la prova in inglese in `web/e2e/interfaccia/lingua-configurazione.spec.ts`.
