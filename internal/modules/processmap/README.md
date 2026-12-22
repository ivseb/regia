# Mappa dei processi

Il modulo `processmap` legge dal database ciò che serve alla mappa d'insieme dei processi: versioni pubblicate, tipi di valutazione, politiche di approvazione e nomi a cui le definizioni rimandano per chiave. È di sola lettura. Non contiene l'editor dei processi, le versioni né l'avanzamento degli elementi: sono nel nucleo (`internal/engine`) e nelle rotte di `internal/api/processes`; qui si trova solo la fotografia per la pagina della mappa.

## Entità e tabelle

Tutte in sola lettura:

- Processi e versioni (`process_definitions`, `process_versions`): solo la versione pubblicata di ogni processo non archiviato; l'elenco di quelli senza versione pubblicata.
- Tipi di elemento (`element_types`): per raggruppare i processi.
- Tipi di valutazione (`review_types`) e team valutatori (`org_units`): per le valutazioni agganciate alle fasi.
- Politiche di approvazione attive (`approval_policies`) e organi di governo (`governance_bodies`): per i passi di approvazione.
- Ruoli sull'oggetto (`roles`): per tradurre le chiavi in nomi.

Le query sono in `internal/processmapsql/map.sql`.

## Flussi principali

- **Leggere la mappa:** `internal/api/processmap/routes.go` → `internal/api/processmap/map.go` (`mappaProcessi`, `LoadMap`) → `queries.go` → `internal/processmapsql/map.sql`.
- **Comporre le fasi e gli agganci:** `internal/api/processmap/map.go` (`buildMap`, `policiesOf`); la prova unitaria è `internal/api/processmap/map_test.go`.

## Punti d'ingresso

- `GET /api/v1/process-map` (`internal/api/processmap/map.go`, registrata da `routes.go`): per ogni processo pubblicato, le fasi in fila e agganciati alle fasi team, valutazioni aperte da regole, approvazioni, gate e azioni.
- `LoadMap` è esportata e usata anche da altri gestori; nessun lavoro periodico né aggancio agli eventi del nucleo.

## Permessi

La rotta richiede solo l'accesso autenticato (`shared.Authed`) e nega il richiedente del portale (`shared.InternalOnly`). Non ci sono permessi dedicati: la mappa mostra nomi e condizioni, non dati degli elementi. `tenant.admin` passa ogni controllo come ogni altro utente interno; il modulo non scrive nulla, quindi non c'è niente da tracciare nel registro (vedi [docs/admin-ex-officio.md](../../../docs/admin-ex-officio.md)).

## Metriche

Nessuna propria: valgono quelle HTTP e del database descritte in [docs/observability.md](../../../docs/observability.md).

## Configurazione

Nessuna.

## Prove

- Unitarie: `go test ./internal/modules/processmap/... ./internal/api/processmap/...`
- Integrazione: `go test -tags devtools -run '^TestReadByModule$' ./internal/itest` (tocca la rotta insieme ad altre letture per modulo).
- Browser: nessuna cartella dedicata; la mappa è aperta da `web/e2e/setup/admin-setup-guide.spec.ts`.
