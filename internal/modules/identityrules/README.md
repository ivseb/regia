# Regole dell'identità aziendale

L'area lega l'identità aziendale agli incarichi: l'IdP decide identità, stato, unità principale e gruppi; Regia decide ruoli, incarichi manuali, organi e sostituzioni. Qui stanno l'unità principale che arriva dal reparto dell'IdP (con la coda «da collocare»), le regole «gruppo IdP ⇒ ruolo sull'unità principale o sull'organizzazione» e la conferma degli incarichi manuali di chi cambia unità. Non contiene l'accesso unico OIDC e SCIM (`internal/platform/auth`, `internal/platform/admin`, `internal/api/scim`) né la gestione dei ruoli (`internal/platform/admin`). Guida: [docs/corporate-identity.md](../../../docs/corporate-identity.md); note: [docs/development/corporate-identity.md](../../../docs/development/corporate-identity.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/identityrules/internal/identityrulessql/*.sql`.

- Gruppi dell'IdP e appartenenze → `idp_groups`, `idp_group_members`.
- Regole «gruppo ⇒ ruolo» → `idp_group_mappings` (ambito: unità principale o organizzazione).
- Incarichi → `role_assignments` (da regola, manuali, con conferma richiesta dopo un cambio di unità); appartenenza alle unità → `unit_members`, `org_units`.
- Persone e ruoli letti → `members`, `roles`.

## Flussi principali

- **Ricalcolo alla modifica:** `internal/modules/identityrules/sync.go` (`Sync`, `syncMember`, `reconcileRules`), registrato in `internal/api/admin/admin.go` con `admin.SetMemberSync(identityrules.Sync)`; gira nella transazione che ha cambiato reparto, gruppi o regole.
- **Creare e vedere in anteprima una regola:** `internal/api/admin/idp_rules.go` (`idpRulePreview`, `idpRuleCreate`), `internal/modules/identityrules/rules.go` (`check`, `Create`, `PreviewRule`).
- **Coda «da collocare»:** `internal/api/admin/idp_rules.go` (`idpUnplaced`, `idpLocate`), `internal/modules/identityrules/queue.go` (`UnplacedQueue`, `Locate`).
- **Conferma o scadenza degli incarichi manuali:** `internal/api/admin/idp_rules.go` (`confirmAssignment`), `internal/modules/identityrules/move.go` (`Confirm`, `Lapse`).
- **Gruppi illeggibili al login:** `internal/modules/identityrules/notice.go` (`WarnGroupsUnreadable`) avvisa chi amministra; lo chiama `internal/platform/admin/groups_notice.go`, registrato in `internal/api/admin/admin.go`.

## Punti d'ingresso

Rotte in `internal/api/admin/idp_rules.go`:

- `GET|POST /api/v1/admin/idp/rules`, `DELETE /api/v1/admin/idp/rules/{id}`, `POST /api/v1/admin/idp/rules/preview`: regole.
- `GET /api/v1/admin/idp/unplaced`, `POST /api/v1/admin/idp/unplaced/locate`: coda da collocare.
- `POST /api/v1/assignments/{id}/confirm`: conferma di un incarico manuale dopo il cambio di unità.

Lavoro periodico: nessuno proprio; `Lapse` è chiamato dal giro della revisione degli accessi (`internal/modules/access/periodic_assignments.go`, lavoro `access`) e revoca gli incarichi non confermati entro la data, avvisando il responsabile dell'unità e la persona.

## Permessi

- Lettura di regole e coda: `tenant.admin` (`shared.AdminOnly`); modifica: `tenant.admin` con sessione (`shared.AdminSession`).
- Confermare un incarico: chi amministra, il responsabile dell'unità dell'incarico o quello della nuova unità principale della persona (`Confirm`).
- Azioni nel registro: `idp.rule.create`, `idp.rule.delete`, `idp.queue.locate`, `assignment.confirm`.
- `tenant.admin` ha `*` e passa ogni controllo (`engine.ActsAsAdmin`): agisce d'ufficio con motivazione e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`; il giro di `Lapse` rientra nel lavoro `access` ([internal/modules/access](../access/README.md)).

## Configurazione

Nessuna variabile d'ambiente. Il comportamento dipende dalle impostazioni dell'identità aziendale dell'organizzazione (pagina Identità aziendale) e dall'intervallo `REGIA_ACCESS_INTERVAL` per la scadenza delle conferme.

## Prove

- Unitarie: `go test ./internal/modules/identityrules/...`
- D'integrazione: `go test -tags devtools -run '^(TestIdPRulePrimaryUnit|TestIdPMoveConfirms|TestIdPUnplacedQueue|TestIdPDepartmentClaim|TestIdPPreviewGroupChanges|TestCorporateIdentityOIDC)$' ./internal/itest`
- Dal browser: `web/e2e/access/corporate-identity.spec.ts`
