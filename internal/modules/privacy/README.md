# Privacy (Vista DPO)

Il modulo `privacy` serve a chi fa il DPO: registro dei trattamenti, DPIA, violazioni dei dati personali con la scadenza delle 72 ore e flussi di dati tra le applicazioni. Non contiene gli incidenti (le violazioni sono incidenti del modulo [`risk`](../risk/README.md): qui stanno solo il segno del DPO, la notifica al Garante e i trattamenti coinvolti) né il catalogo delle applicazioni (`architecture`). Il dettaglio per chi usa le pagine è in [docs/development/dpo-view.md](../../../docs/development/dpo-view.md), la mappa del codice in [docs/development/privacy.md](../../../docs/development/privacy.md).

## Entità e tabelle

- Trattamento (`privacy_treatments`): finalità, base giuridica, categorie di dati e interessati, trasferimenti, conservazione. Letto e scritto.
- Applicazioni di un trattamento (`privacy_treatment_apps`): collegamento al catalogo. Letto e scritto.
- DPIA (`privacy_dpias`): una per trattamento, con stato `draft`, `in_review`, `approved`. Letta e scritta.
- Rischi e controlli della DPIA (`privacy_dpia_risks`, `privacy_dpia_controls`): collegano elementi del registro dei rischi e dei controlli. Letti e scritti.
- Segno di violazione (`privacy_incident_marks`) e trattamenti coinvolti (`privacy_incident_treatments`): scritti dal DPO sugli incidenti.
- Incidenti, applicazioni, valutazioni (`elements`, `ext_incident`, `ext_application`, `ext_review`, `ext_control`, `review_types`, `relations`): letti.
- Persone e ruoli (`members`, `roles`, `role_assignments`) e `notifications`: letti per trovare i DPO e avvisarli.

Le query sono in `internal/privacysql` (`treatments.sql`, `dpia.sql`, `breaches.sql`, `flows.sql`). Le migrazioni sono nel catalogo delle [tabelle](../../../docs/schema.md).

## Flussi principali

- **Registro dei trattamenti:** `internal/api/privacy/routes.go` → `internal/api/privacy/privacy.go` → `treatments.go` → `internal/privacysql/treatments.sql`.
- **DPIA e passaggi di stato:** `internal/api/privacy/privacy.go` (`privacySaveDPIA`, `privacyDPIATransition`) → `dpia.go` → `internal/privacysql/dpia.sql`.
- **Violazione di un incidente:** `internal/api/privacy/privacy.go` (`privacySetBreach`, `privacyNotifyBreach`) → `breaches.go` (`NotifyBreach`, `AlertDPO`) → `internal/privacysql/breaches.sql`.
- **Home e flussi:** `internal/api/privacy/privacy.go` → `home.go`, `flows.go` → `internal/privacysql/flows.sql`.

## Punti d'ingresso

Rotte in `internal/api/privacy/routes.go`, sotto `/api/v1/privacy`:

- `GET /home`: numeri e liste della Vista DPO.
- `GET|POST /treatments`, `GET /treatments.csv`, `GET|PUT|DELETE /treatments/{id}`: registro dei trattamenti ed esportazione.
- `GET|PUT /treatments/{id}/dpia`, `POST /treatments/{id}/dpia/transition`, `GET /dpias`: DPIA.
- `GET|POST /breaches`, `GET|PUT /breaches/{id}`, `POST /breaches/{id}/notification`: violazioni, segno del DPO, notifica al Garante.
- `GET /flows`: flussi di dati dal grafo delle applicazioni.

Il prefisso `privacy` appartiene al modulo «Conformità, rischi e incidenti» (`internal/api/shared/modules.go`): con quel modulo spento le rotte rispondono 404. `AlertDPO` (`breaches.go`) è chiamata dal modulo dei rischi quando un incidente può essere una violazione; avvisa i DPO con un avviso del nucleo (`notify`). Nessun lavoro periodico proprio.

## Permessi

- `privacy.read`: consulta registro, DPIA, violazioni e flussi.
- `privacy.write`: scrive trattamenti e DPIA, segna le violazioni, registra la notifica; implica la lettura.
- Di serie li ha il ruolo `dpo` (che legge anche rischi, incidenti e fornitori); definiti in `internal/platform/rbac/privacy.go`.
- `tenant.admin` passa ogni controllo: l'azione è d'ufficio, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).
- Le azioni registrate nel registro sono `privacy.treatment.*`, `privacy.dpia.*`, `privacy.breach.mark` e `privacy.breach.notify`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/privacy/... ./internal/api/privacy/...`
- Integrazione: `go test -tags devtools -run '^(TestOndata3VistaDPO|TestViolationsOnlyIfClassified|TestViolationSeenFromIncident)$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.
