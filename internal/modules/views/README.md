# Viste salvate

Il modulo `views` gestisce le viste salvate delle liste. Una vista è una query con il modo di mostrarla (colonne, larghezze, raggruppamento, lista o tabella); può essere personale, condivisa con un gruppo o con tutta l'organizzazione, tra i preferiti del menu e predefinita di una pagina per una persona o per l'organizzazione. Non contiene l'esecuzione della query delle liste (le pagine la inviano ai moduli che le servono, per esempio `internal/api/elements`) né i menu (`web/src/nav.ts`).

## Entità e tabelle

- Vista (`views`): pagina, nome, tipo, query, impostazioni di visualizzazione (al massimo 16 KB), ambito (`private`, `group`, `tenant`) e gruppo. Letta e scritta; al massimo 200 viste per persona.
- Preferiti (`view_favorites`): le viste del menu di ciascuna persona. Letti e scritti.
- Predefinite (`view_defaults`): la vista di partenza di una pagina, per persona o per organizzazione. Lette e scritte.
- Gruppi e persone (`groups`, `members`): letti per sapere con quali gruppi si può condividere.

Le query sono in `internal/viewssql/views.sql`.

## Flussi principali

- **Elencare e aprire:** `internal/api/views/routes.go` → `internal/api/views/views.go` (`listViews`, `getView`) → `views.go` (`List`, `Get`) → `internal/viewssql/views.sql`.
- **Creare, cambiare, duplicare, eliminare:** `internal/api/views/views.go` (`createView`, `updateView`, `duplicateView`, `deleteView`) → `views.go` (`Create`, `Update`, `Duplicate`, `Delete`).
- **Preferiti e predefinita:** `internal/api/views/views.go` (`favoriteView`, `defaultView`) → `views.go` (`SetFavorite`, `SetDefault`, `Favorites`).
- **Gruppi per la condivisione:** `internal/api/views/views.go` (`viewGroups`) → `views.go` (`ShareGroups`).

## Punti d'ingresso

Rotte in `internal/api/views/views.go` (registrate da `routes.go`):

- `GET|POST /api/v1/views`: elenco (anche per pagina) e creazione.
- `GET /api/v1/views/favorites`: viste del menu, con il conteggio dei risultati (tetto `CountCap`).
- `GET /api/v1/views/groups`: gruppi con cui si può condividere.
- `PUT /api/v1/views/default`: imposta la vista predefinita di una pagina (per sé o per l'organizzazione).
- `GET|PATCH|DELETE /api/v1/views/{id}`; `POST /api/v1/views/{id}/duplicate`; `PUT /api/v1/views/{id}/favorite`.

Nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

- Ogni persona dell'organizzazione gestisce le proprie viste; le viste private degli altri non si vedono mai.
- Condividere con un gruppo: solo se si fa parte del gruppo. Condividere con tutta l'organizzazione e scegliere la predefinita dell'organizzazione: `tenant.admin`.
- Cambiare una vista condivisa di altri: `tenant.admin` (d'ufficio, anche aprendo una vista di un gruppo di cui non fa parte).
- `tenant.admin` passa ogni controllo, con motivazione quando scavalca qualcuno e traccia nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)). Azioni registrate: `view.create`, `view.update`, `view.delete` e `view.default`.

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/views/... ./internal/api/views/...`
- Integrazione: `go test -tags devtools -run '^TestSavedViews$' ./internal/itest`
- Browser: nessuna cartella dedicata in `web/e2e/`.
