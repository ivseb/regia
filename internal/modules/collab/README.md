# Collaborazione sugli elementi

L'area gestisce commenti con menzioni e allegati di un elemento (richiesta, rischio, change…), con il deposito dei file su disco. Le rotte di osservatori e notifiche stanno nello stesso pacchetto HTTP ma la logica è nel nucleo: `internal/engine/notify` genera avvisi, osservatori e preferenze. Non contiene i documenti con versioni e fasi (`internal/modules/knowledge`) né le note di processo. Note di sviluppo: [docs/development/collaboration.md](../../../docs/development/collaboration.md).

## Entità e tabelle

Schema in `migrations/0000_baseline.sql`; query in `internal/modules/collab/internal/collabsql/*.sql`.

- Commento → `comments` (corpo in JSON con le menzioni risolte, testo semplice per la ricerca, modifica e cancellazione logica).
- Allegato → `attachments` (nome, tipo, dimensione, `sha256`, eventuale commento). Il file sta su disco in `<dati>/files`, indirizzato dal contenuto.
- Letti: `members` (menzioni e autori), `elements` (a cui il commento appartiene).
- Osservatori e notifiche, scritti dal nucleo e non da questo modulo: `watchers`, `notifications`, `notification_prefs`.

## Flussi principali

- **Commentare:** `internal/api/collab/collaboration.go` (`addComment`), `internal/modules/collab/collab.go` (`AddComment`, `ResolveMentions`), `internal/engine/notify` per gli avvisi.
- **Modificare o eliminare un commento:** `internal/api/collab/collaboration.go` (`editComment`, `deleteComment`), `internal/modules/collab/collab.go` (`EditComment`, `DeleteComment`).
- **Allegare un file:** `internal/api/collab/collaboration.go` (`uploadAttachment`), `internal/modules/collab/attachments.go` (`PrepareUpload`, `SaveAttachment`), `files.go` (`FileStore.Put`).
- **Scaricare un allegato:** `internal/api/collab/collaboration.go` (`downloadAttachment`), `internal/modules/collab/attachments.go` (`Download`), `files.go` (`ServedType`).

## Punti d'ingresso

Rotte in `internal/api/collab/routes.go`:

- `GET|POST /api/v1/elements/{id}/comments`, `PATCH|DELETE /api/v1/comments/{id}`.
- `GET|POST /api/v1/elements/{id}/attachments`, `GET /api/v1/attachments/{id}/content`, `DELETE /api/v1/attachments/{id}`.
- `GET|PUT|DELETE /api/v1/elements/{id}/watch`: osservare un elemento.
- `GET /api/v1/notifications`, `GET /api/v1/notifications/count`, `POST /api/v1/notifications/{id}/read`, `POST /api/v1/notifications/read-all`.
- `GET|PUT /api/v1/me/notification-prefs`: preferenze di notifica di chi legge.

Lavori periodici e agganci agli eventi: nessuno in questo modulo (la posta delle notifiche è un lavoro del nucleo, `notify.NewMailer` in `cmd/regia/serve.go`).

## Permessi

- Chi legge l'elemento ne legge commenti e allegati.
- `comment.write` (`rbac.CommentWrite`) per commentare; per allegare serve `comment.write` o `element.write` (`CanUpload`). Di serie lo hanno «Editor», «Architetto», «Governo del portafoglio», «Richiedente (portale)» e altri.
- Ognuno modifica ed elimina i propri commenti e allegati. Azioni nel registro: `comment.create`, `comment.update`, `comment.delete`, `attachment.create`, `attachment.remove`.
- `tenant.admin` ha `*` e passa ogni controllo: può modificare o eliminare anche commenti altrui, d'ufficio con motivazione (`comment.edit` in `engine.RecordByAdmin`), e il registro riporta `admin.by_admin` ([docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in `docs/observability.md`.

## Configurazione

- `REGIA_MAX_UPLOAD_MB` (predefinito 25, da 1 a 4096): dimensione massima di un allegato.
- La cartella dei file è `<dati>/files`, dove `<dati>` è la cartella dati dell'istanza (`cmd/regia/serve.go`).

## Prove

- Unitarie: `go test ./internal/modules/collab/...`
- D'integrazione: `go test -tags devtools -run '^(TestCollaboration|TestPortalDraftAttachmentsAndOutcome)$' ./internal/itest`
- Dal browser: nessuna prova dedicata; commenti e allegati passano dalle prove delle schede che li usano (per esempio `web/e2e/work/`).
