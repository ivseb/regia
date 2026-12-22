# Problemi

Il modulo `problems` porta «dal problema all'azione»: da una vulnerabilità, un blocco del gate, un requisito non soddisfatto o un'aderenza mancante crea il lavoro nel team dell'applicazione e tiene traccia del collegamento, senza riscrivere i dati del problema. Non contiene i problemi stessi: vulnerabilità, gate, requisiti e continuità restano nei loro moduli, che registrano un tipo di problema con `RegisterKind`. Eccezioni, deroghe, override e pull request di adozione si leggono da lì per mostrarli sulla stessa riga.

## Entità e tabelle

- Collegamento di un problema (`problem_links`): sorgente (tipo e riferimento), applicazione, azione (`work_item`, `exception`, `override`, `adoption_pr`) e destinazione. Letto e scritto.
- Relazione `raised_from` (`relation_types`, `relations`): dal lavoro creato all'applicazione o al requisito da cui nasce. Letta e scritta.
- Lavoro creato (`elements`, `spaces`, `org_units`): un elemento di tipo `task` nello spazio del team dell'applicazione. Letto e scritto (anche la scadenza).
- Dati dei problemi letti dagli altri moduli: `findings`, `gate_decisions`, `gate_overrides`, `vuln_exceptions`, `vuln_exception_findings`, `pipeline_adoptions`, `ext_requirement`, `ext_application`, `ext_exception`, `ext_impact`, `members`, `options`.

Le query sono in `internal/problemsql` (`links.sql`, `subject.sql`, `work.sql`). Colonne nel [catalogo delle tabelle](../../../docs/schema.md).

## Flussi principali

- **Contesto di un problema:** `internal/api/problems/routes.go` → `internal/api/problems/problems.go` (`problemContext`) → `problems.go` (`Context`, `Links`) → `internal/problemsql/subject.sql`.
- **Creare il lavoro:** `internal/api/problems/problems.go` (`problemWorkItem`) → `problems.go` (`CreateWork`) → `internal/problemsql/work.sql` (e `internal/modules/work` per l'elemento).
- **Collegare o scollegare un lavoro che c'è:** `internal/api/grc/compliance_manageable.go` → `links_manageable.go` (`LinkWork`, `UnlinkWork`) → `internal/problemsql/links.sql`.
- **Aggiungere un tipo di problema:** un modulo chiama `RegisterKind` (`problems.go`); l'esempio è `internal/modules/continuity/problems.go`.

## Punti d'ingresso

Rotte in `internal/api/problems/problems.go` (registrate da `routes.go`):

- `GET /api/v1/problems/context`: azioni possibili e collegamenti di un problema (`kind`, `ref`).
- `POST /api/v1/problems/work-items`: crea il lavoro nel team dell'applicazione.
- `POST /api/v1/problems/links`: registra un collegamento (eccezione, override, pull request di adozione).
- `GET /api/v1/elements/{ref}/problems`: i problemi da cui nasce un elemento di lavoro.

Rotte in `internal/api/grc/compliance_manageable.go`: `POST /api/v1/problems/work-links` e `DELETE /api/v1/problems/links/{id}`.
Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- `element.read`: contesto e origini di un elemento.
- `element.write`: creare un lavoro, aggiungere, collegare e scollegare un collegamento.
- `tenant.admin` passa ogni controllo: l'azione è d'ufficio, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).
- Azioni registrate: `problem.work_item`, `problem.work_link`, `problem.work_unlink`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/problems/...`
- Integrazione: `go test -tags devtools -run '^(TestComplianceManageable|TestContinuity|TestWave2Crisis)$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.
