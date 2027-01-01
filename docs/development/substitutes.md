# Sostituti per assenza

Parte della configurazione delegata (seconda ondata). Chi si assenta nomina un sostituto per un periodo: nel periodo il sostituto decide i passi di approvazione al suo posto. Il codice nuovo sta qui:
- **Migrazione:** `0164_sostituti.sql`.
- **Regole:** `internal/engine/approval/substitutes.go` (elenco, nomina, revoca, nome di chi si sostituisce).
- **Notifica:** `internal/engine/notify/substitutes.go` (tipo `delegation`, senza elemento).
- **HTTP:** `internal/api/approvals/delegations.go`.
- **Interfaccia:** `web/src/pages/approvals/Substitutes.tsx` (sezione «Quando sei assente»), `web/src/api/substitutesApi.ts`; aree i18n `sostituti`, `errors-sostituti`, `configurazione-sostituti` (etichette dell'audit).
- **Test:** `internal/itest/approvals_substitutes_test.go`, `web/e2e/access/substitutes.spec.ts`.

## Dati

La tabella `delegations` c'è dalla 0001 (`from_member_id`, `to_member_id`, `scope`, `valid_from`, `valid_to`), con la RLS del tenant e i vincoli `valid_to > valid_from` e niente deleghe a se stessi. La 0164 aggiunge:
- `created_by` (chi ha nominato: la persona o chi amministra), `created_at`, `note` (al massimo 500 caratteri);
- due indici per periodo: `(tenant_id, to_member_id, valid_to, valid_from)` e `(tenant_id, from_member_id, valid_to)`;
- la RLS solo se mancasse (non manca: la attiva il ciclo finale della 0001).

`scope`: `approvals` o `all`. Tutti e due passano al sostituto i passi di approvazione (ogni punto che legge la tabella accetta tutti e due). Con `all` il sostituto ha in più, per il periodo, gli incarichi dati al titolare di persona:
- sugli elementi, attraverso `element_assigned` (riservatezza, coinvolgimento, firme);
- sull'organizzazione, nel calcolo dei permessi (`auth.loadMemberPermissions`), esclusi i ruoli con `*`, `tenant.admin`, `access.review` o `access.import`: chi sostituisce non amministra e non gestisce gli accessi.

`substituted_members(persona)` dà i titolari sostituiti adesso. Non passa ciò che il titolare ha attraverso i suoi gruppi o le sue unità, e non è ricorsiva: il sostituto del sostituto non subentra. La prova è `TestSubstituteHoldsAssignmentsButNotAdmin`.

## Chi legge la tabella

Il motore la leggeva già, senza che nessuno la scrivesse:
- `approval.go`, `mayDecide`: decide chi è candidato, oppure chi ha una sostituzione valida (`now() between valid_from and valid_to`) da un candidato. La decisione finisce nell'audit `approval.decision` con `on_behalf_of`.
- `approval.go`, `Inbox`: il CTE `who` aggiunge le persone sostituite. **Un passaggio solo**: non è ricorsivo.
- `notify.go`, `ApprovalActive`: la notifica del passo attivo va anche ai sostituti.
- `internal/modules/work/timesheet/timesheet.go` e `timesheet_approval.go` (stessa cartella): settimane da approvare.

In `approval.go` la sostituzione aggiunge solo due campi: `InboxItem.OnBehalfOf` (riempito da `markOnBehalf`, che non costa nulla se l'attore non sostituisce nessuno) e `StepView.OnBehalfOf` (in `ForElement`, quando il passo si può decidere solo per sostituzione). Tutti e due sono il nome di chi si sostituisce.

## Regole della nomina

`CreateDelegation`:
- **Permessi:** ognuno per sé; per gli altri `tenant.admin`, lo stesso permesso di Configurazione → Organizzazione → Persone. Per un'altra persona le modifiche vogliono una sessione con cookie, non un token API (come `adminSession`).
- **Persone:** chi si assenta e il sostituto sono attivi; il sostituto non è un richiedente del portale, un revisore o un servizio; niente deleghe a se stessi.
- **Date:** giorni interi nel fuso dell'organizzazione (`engine.TenantLocation`), dal primo all'ultimo compreso. `valid_to` è la fine dell'ultimo giorno. L'ultimo giorno non è prima del primo e non è passato; al massimo 366 giorni. Se il primo giorno è oggi, `valid_from` è adesso (`greatest(primo giorno, now())`): così, dopo una revoca, si nomina subito un altro sostituto senza sovrapposizioni.
- **Sovrapposizione:** la stessa persona non ha due sostituti nello stesso periodo.
- **Ciclo:** si rifiuta A→B se B→A è valida in parte dello stesso periodo.
- **Catena:** si rifiuta A→B se B è a sua volta assente con un sostituto nello stesso periodo. Il motore segue un passaggio solo: le approvazioni di A arriverebbero a B, che è via, e non a chi sostituisce B.
- **Avviso, non errore:** se chi si assenta sostituisce qualcuno (X→A) nel periodo, la nomina passa con `warnings` (`absent_is_substitute`, con nome e date). Le approvazioni di X restano ad A e non passano a B.
- I controlli guardano solo le sostituzioni non ancora finite, sotto un lock di transazione per tenant (`pg_advisory_xact_lock`): due nomine contemporanee non li superano insieme.
- I messaggi d'errore dicono chi e quando. Le date sono nella lingua della richiesta (`langCtx`); i parametri sono nome, sostituto, dal, al.

**Codici d'errore:** `validation.delegation.self`, `member_inactive`, `not_eligible`, `dates`, `past`, `too_long`, `overlap`, `cycle`, `chain`, `ended`. Più quelli comuni: `required`, `not_found`, `invalid_value`, `date_invalid`, `too_long` della nota.

## Revoca

`RevokeDelegation`:
- una sostituzione in corso si chiude adesso (`valid_to = now()`);
- una futura si cancella;
- una già finita dà `validation.delegation.ended`.

Può revocare chi si assenta o chi amministra. Con la rotta `/members/{id}/…` la sostituzione deve essere di quella persona (altrimenti 404).

## Audit e notifiche

**Audit:**
- `delegation.create` e `delegation.revoke`, entità `delegation`;
- payload: `from_member_id`, `to_member_id`, `scope`, `valid_from`, `valid_to`, `from_date`, `to_date` e, per la revoca, `was` (future | active);
- solo identificativi e date, come vuole la regola dell'audit. I nomi li mette il registro, che conosce gli autori;
- etichette e filtro «Sostituti» in `AuditLog.tsx`.

**Notifica `delegation`:** al sostituto, senza elemento (`EmitDirect`), nella sua lingua. Eventi:
- `named`: la persona stessa ti ha nominato;
- `named_by`: chi amministra ti ha nominato sostituto di qualcuno (payload `actor`);
- `revoked`.

Nel payload le date sono AAAA-MM-GG: le scrivono `describeDelegation` (email) e `web/src/pages/todo/notifications/organizationNotices.tsx` (`dayText`). La notifica apre `/profile#sostituti`. Il tipo si può silenziare nelle preferenze («Sostituzioni»).

## API

```
GET    /api/v1/me/delegations                   {absences, substituting}
POST   /api/v1/me/delegations                   {to_member_id, scope, from, to, note} → 201 {delegation, warnings}
DELETE /api/v1/me/delegations/{id}              204
GET    /api/v1/members/{id}/delegations         per chi amministra (o la persona stessa)
POST   /api/v1/members/{id}/delegations
DELETE /api/v1/members/{id}/delegations/{did}
```

Una sostituzione ha:
- `from_date` e `to_date` (giorni nel fuso dell'organizzazione), `valid_from` e `valid_to`;
- `status`: future, active o past;
- `created_by`: il nome di chi ha nominato, solo se non è la persona stessa;
- `note`.

Gli elenchi tengono le sostituzioni finite per 90 giorni.

## Interfaccia

- **Profilo**, «Quando sei assente»: scelta della persona, date, ambito con la spiegazione, nota, conferma con gli avvisi, elenco delle tue assenze (con revoca) e di chi sostituisci. Non compare ai richiedenti del portale.
- **Scheda della persona** (Configurazione → Persone): la stessa sezione per un'altra persona (`SostitutiSection memberId memberName`).
- **«Come sostituto di …»:**
  - casella delle approvazioni (`Inbox.tsx`);
  - chip nella decisione di «Da fare» (`TodoDecisions.tsx`, dove `TodoDecision` eredita il campo da `InboxItem`);
  - sopra i pulsanti del passo nella scheda della richiesta (`ElementApprovals.tsx`).
