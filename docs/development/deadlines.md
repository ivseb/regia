# Scadenze e classi di deroga

Il modulo tiene due cose in comune a deroghe ai requisiti, eccezioni sulle vulnerabilità e piani di rimedio: le **classi di deroga** (durata massima, rinnovi ammessi, preavviso) e la **coda unica delle scadenze**, a cui ogni modulo aggiunge le sue righe. Serve a chi amministra le deroghe, a chi deve rinnovarle e a chi sviluppa un modulo con qualcosa che scade. Guida per chi usa: [deroghe](../waivers.md). Le regole delle deroghe ai requisiti sono in [requirements.md](requirements.md) e [requirements-module.md](requirements-module.md); il resto è in [devsecops.md](devsecops.md).

## Codice
- Pacchetto `internal/modules/deadlines`:
  - `classes.go`: `Class`, `ClassInput`, `Case` (i fatti di una richiesta), `Assign`, `ListClasses`, `CreateClass`, `UpdateClass`;
  - `queue.go`: `Item`, `Filter`, `Source`, `Register`, `Kinds`, `List`, `Count`, `CanRenew`, `DueItem`;
  - `sources.go`: le cinque sorgenti proprie (deroghe, eccezioni, piani, tappe, override del gate);
  - `facts.go`: `RatificaNegata`.
- Rotte in `internal/api/deadlines/waivers.go`:
  - `GET|POST /api/v1/waiver-classes`, `PATCH /waiver-classes/{id}`;
  - `GET /api/v1/deadlines` (coda);
  - rinnovi e tappe, che stanno nei moduli proprietari: `POST /requirements/exceptions/{ref}/renew`, `POST /devsecops/vuln/exceptions/{id}/renew`, `POST /devsecops/vuln/plan-steps/{id}/done`;
  - `GET /governance/bodies/{id}/to-ratify` (decisioni da ratificare).
- Migrazione `0335_classi_di_deroga.sql` (`waiver_classes` e i rinnovi contati).
- Altre sorgenti si registrano da fuori: `internal/modules/grc/core/deadlines.go` (rinnovo evidenza), `internal/modules/risk/overview/deadlines_register.go` (riesame e trattamento dei rischi), `internal/modules/sectest/deadlines.go` (test di sicurezza).
- Web: `web/src/pages/governance/Deadlines.tsx`, `web/src/pages/devsecops/WaiverClasses.tsx`, client `web/src/api/waiversApi.ts`. La coda alimenta anche «Da fare» (`internal/api/todo/todo_sections.go`).
- Testi: `web/src/i18n/{it,en}/waivers.ts`, `waivers-plan.ts`, `whoApproves-deadline.ts`.

## Modello
- **`waiver_classes`:** `key` (minuscole, cifre e `_`, massimo 40), `name`, `applies_to` (`requisito`, `vulnerabilita`, `piano_rimedio`), `condition`, `max_days`, `max_renewals`, `notice_days` (14 di partenza), `body_kind` (solo descrittivo), `ratify_in_meeting`, `source` (la norma o la politica), `ordinal`, `archived`.
- **Coda:** non ha tabelle. Ogni `Source` ha un tipo di riga (`Kind`) e una funzione `Load` che restituisce le righe visibili a chi guarda. Tipi: `evidenza`, `riesame`, `trattamento`, `deroga`, `eccezione`, `piano_rimedio`, `tappa`, `override_gate`, `pentest`.
- **Riga (`Item`):** chiave, oggetto, classe, organo che decide, data di scadenza, giorni rimasti, rinnovi fatti e massimi, stato (`in_vigore`, `scaduta`, `da_fare`, `in_ritardo`) e azioni possibili (`open`, `renew`, `revoke`, `step_done`).
- **Permessi:** la coda chiede `element.read`. Le classi si creano e si modificano con `tenant.admin`, `process.admin` o `devsecops.admin`.

## Regole
- **Assegnazione della classe** (`Assign`): vale la prima, per ordinale, che si applica al tipo di richiesta e la cui condizione è vera sui fatti del caso: `tipo`, `gravita`, `risk_level`, `criticita`, `rinnovo`. Se nessuna classe vale, restano i massimi di sempre. Il caso passa a «Chi approva» anche come `waiver_class` (`Case.Extra`).
- **Validazione di una classe:** nome 1-120 caratteri; almeno un tipo ammesso; condizione valida e al massimo 2000 caratteri; durata 1-1095 giorni; rinnovi 0-10; preavviso 0-120 giorni; fonte al massimo 500. Ogni modifica è nell'audit.
- **Chi decide** non sta nella classe: lo dicono le regole di «Chi approva» con la condizione `waiver_class`.
- **Finestra di rinnovo** (`CanRenew`): si rinnova se mancano al massimo `notice_days` giorni, o se la scadenza è passata da non più di 30 giorni (`RenewGrace`), e finché i rinnovi fatti non raggiungono il massimo. La coda guarda indietro per 90 giorni (`LookbackDays`).
- **Azioni sulle righe:** la deroga ha «apri», «rinnova» (se non c'è già un rinnovo in corso) e «revoca» (se in vigore). L'override del gate ha «apri» e «revoca». Le azioni vere stanno nelle rotte dei moduli: la coda dice soltanto quali sono ammesse.
- **Visibilità:** chi non legge le vulnerabilità vede le tappe che deve fare lui e quelle dei piani del suo team; le eccezioni sulle vulnerabilità sono limitate allo stesso modo (`TeamExceptionSQL`, `vulnScope`). Gli elementi riservati restano nascosti a chi non è autorizzato.
- **Filtri** della coda: giorni (`Within`), tipo, organo (per id, tipo o nome), stato. I totali per tipo sono calcolati prima del filtro sul tipo. L'ordine è per scadenza e poi per chiave.
- **`Count`** conta le righe non scadute entro N giorni, per «Da fare».
- **Nuova sorgente:** chiamare `deadlines.Register` da un `init()` del proprio modulo; la stessa chiave sostituisce la sorgente precedente. Per una riga semplice basta `DueItem`.
- **Ratifica negata:** `RatificaNegata` dice se un organo ha rifiutato di ratificare una decisione presa fuori seduta, ed è il fatto `ratification_denied` per i processi.

## Prove
- Integrazione: `internal/itest/governance_waivers_uniform_test.go`; la coda è toccata anche da `todo_sections_test.go`, `grc_compliance_test.go`, `grc_risks_test.go`, `testmgmt_security_test.go`, `requirements_test.go`.
- Browser: `web/e2e/governance/waivers.spec.ts`, `move-exits.spec.ts`.
