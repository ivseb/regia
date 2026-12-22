# Fornitori

Il pacchetto `internal/modules/suppliers` contiene le query dei fornitori come unità dell'organigramma e del loro portale: l'anagrafica (un fornitore è un'unità `org_units` di tipo `supplier`, con le sue persone), gli affidamenti di un'applicazione con date di inizio e fine, il perimetro di lavoro delle persone del fornitore, il lavoro assegnato dal portale e il lavoro di sicurezza (test di sicurezza e change) che un fornitore esterno prende in carico o restituisce. Le regole e le rotte stanno in `internal/api/suppliers`. Non contiene i fornitori ICT e i contratti (registro delle informazioni, in [`risk`](../risk/README.md)) né i work package dei fornitori di progetto con SAL e deliverable (in [`projects`](../projects/README.md)).

## Entità e tabelle

- Fornitore (`org_units` con `kind = 'supplier'`) e sue persone (`unit_members`, `members`): letti e scritti.
- Affidamento (`role_assignments` con il ruolo `supplier`, `holder_unit_id` = fornitore, `element_id` = applicazione): scritto da «assegna» e «revoca»; non dà permessi, il perimetro lo calcola la funzione `perimeter_apps`.
- Lavoro di sicurezza del fornitore (`supplier_security_work`): scritto dalla presa in carico e dalla restituzione.
- Test di sicurezza, change e rilievi collegati (`ext_security_test`, `findings`, `elements`, `relations`, `relation_types`): letti; il lavoro del portale crea elementi nello spazio del team e li collega all'applicazione (`ext_application`, `spaces`).

Le query sono in `internal/vendorsql` (`suppliers.sql`, `assignments.sql`, `work.sql`, `security_work.sql`).

## Flussi principali

- **Anagrafica e affidamenti:** `internal/api/suppliers/routes.go` → `internal/api/suppliers/suppliers.go` (`createSupplier`, `assignToSupplier`, `revokeSupplierAssignment`) → `suppliers_queries.go` → `internal/vendorsql/suppliers.sql`, `assignments.sql`.
- **Portale del fornitore:** `internal/api/suppliers/suppliers.go` (`supplierPortal`, `supplierVulns`) → `suppliers_queries.go` (perimetro) → `internal/vendorsql/assignments.sql`.
- **Lavoro assegnato dal portale:** `internal/api/suppliers/supplier_work.go` → `work_queries.go` → `internal/vendorsql/work.sql`.
- **Lavoro di sicurezza consegnato a un fornitore:** `internal/api/suppliers/supplier_security.go` → `security_work_queries.go` → `internal/vendorsql/security_work.sql`.

## Punti d'ingresso

Rotte in `internal/api/suppliers/` (registrate da `routes.go`):

- Gestione (`suppliers.go`): `GET|POST /api/v1/suppliers`, `GET|PATCH /api/v1/suppliers/{id}`, `POST /api/v1/suppliers/{id}/members`, `POST /api/v1/suppliers/{id}/assignments`, `POST /api/v1/supplier-assignments/{id}/revoke`; `GET /api/v1/supplier-assignments` (a chi è affidata un'applicazione).
- Portale del fornitore (`suppliers.go`): `GET /api/v1/supplier-portal`, `GET /api/v1/supplier-portal/vulnerabilities` (e `{id}`), `POST /api/v1/supplier-portal/vulnerabilities/actions`.
- Lavoro assegnato (`supplier_work.go`): `/api/v1/supplier-portal/work` (elenco, creazione, `{ref}`, `PATCH`, `POST {ref}/transition`).
- Lavoro di sicurezza (`supplier_security.go`): `GET|POST /api/v1/security-tests/{ref}/supplier-work`, `POST .../supplier-work/{id}/{decision}`, `GET /api/v1/supplier-portal/security-work` e `POST .../{id}/{decision}`, `GET /api/v1/changes/{ref}/external-reports`.

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- Gestire fornitori e affidamenti (`canManageSuppliers`): `tenant.admin` o `devsecops.admin`.
- `element.read`: elenco di chi ha in affidamento un'applicazione.
- Portale: solo le persone appartenenti a un fornitore ; vedono ciò che il perimetro `perimeter_apps` consente, con i limiti di rotta di `internal/api/shared/perimeter.go`.
- Lavoro di sicurezza consegnato a un fornitore: `element.read` insieme a `devsecops.vuln` o `tenant.admin`.
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `supplier.create`, `supplier.update`, `supplier.assign`, `supplier.revoke`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/suppliers/... ./internal/api/suppliers/...`
- Integrazione: `go test -tags devtools -run '^(TestSupplierUnitManagedOnItsPage|TestProvidersScope|TestSupplierSecurityHandoff|TestSupplierRequiresMFAProof)$' ./internal/itest`
- Browser: `web/e2e/governance/suppliers.spec.ts` e `web/e2e/governance/supplier-work.spec.ts`.
