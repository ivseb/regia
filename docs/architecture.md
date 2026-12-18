# Architettura del codice

Questa pagina serve a chi apre il repository per la prima volta: dove sta cosa, come passa una richiesta, dove si aggiunge una funzione. Le regole di scrittura sono in [AGENTS.md](../AGENTS.md); i dettagli di ogni funzione in [development.md](development.md).

## In una frase

Regia è un solo binario Go (`cmd/regia`) che contiene il server HTTP, le migrazioni del database e il frontend React già compilato. I dati stanno in PostgreSQL; ogni organizzazione (tenant) è isolata dalla sicurezza a livello di riga (RLS) del database.

## Cartelle

```
cmd/regia          avvio del server e comandi di amministrazione (tenant, member, backup, …); con il tag devtools anche «dev» e «bench»
cmd/regia-ci       comando per le pipeline dei clienti (solo libreria standard)
internal/api       HTTP: rotte, decodifica, permessi, risposte
internal/modules   un pacchetto per area funzionale: regole e query
internal/engine    nucleo comune: elementi, tipi, processi, transizioni, campi, query, approvazioni, notifiche
internal/ai        fornitori dei modelli, budget, strumenti dell'assistente
internal/platform  infrastruttura: db, auth, rbac, audit, i18n, config, tenant, backup
internal/itest     prove d'integrazione con un PostgreSQL vero (tag devtools)
internal/devtools  finti connettori e fornitore AI finto: solo con il tag devtools
internal/bench     dati sintetici e misure di prestazione: solo con il tag devtools
internal/webui     incorpora il frontend compilato
migrations         schema del database, file SQL numerati
web/src            frontend React + TypeScript
web/e2e            prove dal browser (Playwright), una cartella per area
docs               documentazione per chi usa, amministra e sviluppa
deploy, ci         immagini, unità systemd, involucri per le pipeline dei clienti
scripts            generatori (i18n, contrasto) e dati di prova
```

## Strati e dipendenze

```
cmd → api → modules → engine → platform
```

Le dipendenze vanno solo in questo verso. Un modulo non importa `internal/api`; il nucleo non importa i moduli. Quando il nucleo deve chiamare un modulo (per esempio per sapere chi ha preparato l'oggetto di un'approvazione) il modulo si registra all'avvio con una funzione (`approval.RegisterPreparers`, `Register(eng, ap)`).

- **`internal/api`** traduce HTTP in chiamate: legge il corpo, controlla il permesso, apre la transazione dell'organizzazione e restituisce JSON. Il codice nuovo non scrive SQL qui: lo mette nel modulo. Esistono ancora endpoint con SQL nel pacchetto api; si spostano quando li si tocca.
- **`internal/modules/<area>`** contiene le regole di un'area: validazioni, stati, query. Ogni modulo espone `Register` (servizio) e, se serve, `Provision` (dati iniziali di una nuova organizzazione).
- **`internal/engine`** è ciò che tutti i moduli usano: elementi con tipo, processo e campi; transizioni; il linguaggio di ricerca; le approvazioni (`engine/approval`) e le notifiche (`engine/notify`).
- **`internal/platform`** non sa nulla del dominio.

## Una richiesta, dall'inizio alla fine

1. `internal/api/server.go` registra la rotta: `mux.HandleFunc("POST /api/v1/…", can(rbac.X, s.handler))`. `can` verifica sessione o token e permesso.
2. Il gestore decodifica il corpo (`decodeJSON`) e apre la transazione dell'organizzazione con `tenantJSON(s, w, r, p, readOnly, status, func(tx) …)`, che usa `db.InTenant`: imposta `app.tenant` e `app.member`, così ogni query vede solo le righe dell'organizzazione e chi la esegue.
3. Il gestore chiama il modulo o il nucleo, che legge e scrive con `tx` e registra le modifiche nel registro (`platform/audit`).
4. Gli errori tipizzati del nucleo (`engine.ErrForbidden`, `engine.InvalidCode`, …) diventano risposte `application/problem+json` con un codice stabile, tradotto dal frontend con i cataloghi.

## Database

- Il motore delle migrazioni (`internal/platform/db/migrate.go`) applica in ordine i file di `migrations/` all'avvio, sotto un lock, e verifica che i file già applicati non siano cambiati (SHA-256).
- Ogni tabella di un'organizzazione ha `tenant_id` e chiama `enable_tenant_rls`. L'applicazione si collega con un ruolo soggetto alla RLS; le migrazioni con il proprietario dello schema.
- La riservatezza delle singole richieste (`conf_viewer_ok`) si aggiunge alla RLS.

## Frontend

- `web/src/router.tsx` definisce le pagine (TanStack Router); le pagine stanno in `web/src/pages`.
- Le chiamate al server passano da `call<T>()` di `web/src/http.ts`; ogni area ha il suo `<area>Api.ts` con i tipi delle risposte. Lo stato del server si legge con react-query.
- I testi stanno in `web/src/i18n/{it,en}/<area>.ts`; `scripts/gen-i18n.mjs` genera i pacchetti caricati a richiesta. Le chiavi, in inglese, iniziano con il prefisso del file (la parte del nome prima del trattino).

## Come si aggiunge…

**Un endpoint.** Rotta in `internal/api/server.go` con il permesso; gestore in un file dell'area in `internal/api`; logica e SQL nel modulo; prova d'integrazione in `internal/itest`; tipo e funzione nel `<area>Api.ts` del web.

**Una tabella o una colonna.** Nuova migrazione `migrations/NNNN_<what>.sql` (numero successivo all'ultimo, nome in inglese) con `tenant_id`, chiave primaria `(tenant_id, id)`, `enable_tenant_rls` e gli indici sulle chiavi esterne.

**Un modulo.** Pacchetto `internal/modules/<area>` con `Register` e, se serve, `Provision`; voce in `internal/api/modules.go` (nome, descrizione, se parte spento); permessi in `internal/platform/rbac`; pagina in `web/src/pages/<area>`; documento in `docs/development/`.

**Una pagina.** Componente in `web/src/pages/<area>/`, rotta in `web/src/router.tsx`, testi in `web/src/i18n/{it,en}/<area>.ts`, prova in `web/e2e/<area>/`.

## Prove

| Tipo | Dove | Come si lanciano |
|---|---|---|
| Unitarie Go | accanto al codice | `go test ./internal/<pacchetto>` |
| Integrazione | `internal/itest` | `go test -tags devtools -run TestNome ./internal/itest` (avvia un PostgreSQL incorporato; il tag `devtools` è obbligatorio) |
| Unitarie web | `web/test` | `cd web && pnpm test` |
| Browser | `web/e2e/<area>` | `make web build-dev && cd web && E2E_BIN=bin/regia-dev pnpm exec playwright test e2e/<area>/<file>` |

La suite completa gira su GitHub a ogni push su `main` (workflow `ci` ed `e2e`); se entrambi sono verdi, il workflow `deploy` installa l'istanza di prova e la demo.
