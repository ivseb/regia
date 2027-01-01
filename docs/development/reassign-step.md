# Riassegnare un passo di approvazione fermo

Fa parte della configurazione delegata (seconda ondata). Un passo ancora aperto di una richiesta in attesa può
fermarsi: lo sponsor è uscito, l'organo non si riunisce, nessuno dell'insieme risponde. Chi amministra l'iter lo
affida a una persona precisa, con una motivazione obbligatoria.

## Chi può

`approval.CanAdminister(actor, stage, subject, typeKey)` (`internal/engine/approval/admin.go`): `tenant.admin`
sempre, oppure il permesso d'area dell'iter (stage-gate, fasi e change request → `process.admin`; budget e
trasferimenti → `finance.write`; rischi → `risk.admin`; vulnerabilità e gate → `devsecops.admin`; deroghe ai requisiti → `requirements.admin`; documenti
controllati e timesheet → solo `tenant.admin`). Per un passo: `stage` = `approval_policies.stage` della politica
della richiesta (vuoto se la richiesta non ha politica), `subject` = `approval_requests.subject`, `typeKey` = chiave
del tipo dell'elemento.

## Dati

Migrazione `0165_riassegna_passo.sql`, su `approval_steps`: `reassigned_from` (testo leggibile di chi decideva
prima: «Sponsor · Marta Ferri», il nome dell'organo, l'elenco dell'insieme), `reassigned_by`, `reassigned_at`,
`reassign_reason`. Il passo ricorda solo l'ultima riassegnazione; tutte restano nella storia e nell'audit. Il testo
si salva com'era perché ruoli, organi e insiemi possono cambiare dopo.

## Motore

`Service.Reassign(ctx, tx, actor, stepID, memberID, reason)` in `internal/engine/approval/reassign.go`:

- controlli, in ordine: passo esistente (404), `CanAdminister` (403), motivazione (`validation.approval.reassign_reason`),
  passo e richiesta ancora `pending` (`reassign_closed`), persona attiva, non del solo portale, non di servizio né
  auditor e con accesso valido (`reassign_member`), non chi ha chiesto l'approvazione se il soggetto ha la
  separazione dei compiti (`reassign_requester`), diversa da quella già unica candidata (`reassign_same`);
- il passo diventa della persona come se la politica l'avesse indicata per nome: `approver_member_id` impostato,
  ruolo, organo e insieme (`approver_pool`, righe di `approval_step_members`) tolti. Vale per i passi attivi e futuri;
  i passi paralleli con lo stesso ordinale non cambiano;
- `approval_refresh_assignees(request)` ricalcola gli assegnatari: «Da fare» (`Inbox`) li legge, quindi il passo
  esce dalla casella di chi lo aveva ed entra in quella della persona nuova;
- se il passo è attivo, avviso `approval` (payload con `reassigned: true`) alla persona nuova e ai suoi delegati;
  per un passo futuro l'avviso arriva quando si attiva, come sempre;
- storia della richiesta: `activities` con `kind = 'approval'`, `field_key = 'reassigned'`, `added = {step_id, from,
  to, reason}`; audit `approval.step.reassign` con `before` (descrizione, membro, organo, ruolo, insieme) e `after`.

Le decisioni già prese (anche in seduta o per delega) non si toccano: si riassegnano solo i passi in attesa. Dopo
la riassegnazione valgono le deleghe a tempo della persona nuova; un passo tolto a un organo non si decide più in
seduta (`meetingAuthority` vuole l'organo del passo).

`ForElement` chiama `fillReassign`, che aggiunge a ogni `StepView` `can_reassign` (passo e richiesta aperti e chi
guarda amministra l'iter) e `reassigned_from`, `reassigned_by` (nome), `reassigned_at`, `reassign_reason`.

## API

`POST /api/v1/approvals/steps/{id}/reassign` con `{"member_id": "…", "reason": "…"}` → 204
(`internal/api/approvals/approval_reassign.go`). Errori di validazione 422 con i code `validation.approval.reassign_*`
(testi in `web/src/i18n/{it,en}/errors-riassegna.ts`).

## Interfaccia

- `web/src/pages/approvals/ReassignStep.tsx`: `ReassignStep` (pulsante «Riassegna…» sotto il passo e dialogo con selettore
  di persona `EntitySelect kind="member"` senza i richiedenti, motivazione e frasi su cosa succede) e
  `ReassignedNote` (riga «Riassegnato da … a … il … (chi): «motivo»»). Li usa `StepRow` in [ElementApprovals.tsx](../../web/src/pages/elements/ElementApprovals.tsx).
- Chiamata in `web/src/api/reassignApi.ts`; campi del passo nel tipo `Step` di `web/src/api/elementTypes.ts`.
- Testi: area `riassegna` (`web/src/i18n/{it,en}/reassign.ts`), voce della storia
  `work.elementsections.h.approvalReassigned` (`i18n/{it,en}/work/reassign.ts`), etichetta dell'audit
  `settings.audit.action.approval.step.reassign` (`settings-reassign-audit.ts`, `AuditLog.tsx`).

## Test

- `internal/itest/approvals_reassign_test.go` (`go test -tags devtools -count=1 -run Riassegn ./internal/itest/`): passo dello sponsor
  riassegnato da `process.admin`, casella della persona nuova e non più dello sponsor, decisione e avanzamento,
  storia, audit e avviso; motivazione obbligatoria, persona del solo portale, stessa persona, passo già deciso,
  `finance.write` che non tocca uno stage-gate, `can_reassign` falso per chi non amministra.
- `web/e2e/demand/reassign.spec.ts`: dalla scheda Approvazioni, dialogo, riga del passo, storia, casella; da telefono.
