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

### Contratto delle rotte

Ogni registrazione in `internal/api` compare in [testdata/routes.tsv](../internal/api/testdata/routes.tsv) con il modello della rotta, il modulo, il controllo d'accesso e il perimetro di lettura. `TestRouteContract` confronta l'elenco con le chiamate a `Handle` e `HandleFunc`, incluse quelle nei cicli. Aggiungi la dichiarazione insieme al gestore. La prova segnala anche le righe obsolete.

- `core` indica le funzioni sempre disponibili. Le altre chiavi corrispondono ai moduli che l'organizzazione può attivare.
- La terza colonna indica la funzione che protegge la rotta, compreso l'eventuale permesso. Gli alias locali `pa`, `h` e `read` usano `inTenant`, `ad` richiede l'amministrazione dell'organizzazione, `fr` la lettura finanziaria e `push` la scrittura DevSecOps anche su unità.
- `tenant-actor` limita la lettura all'organizzazione e al perimetro della persona. Il modulo verifica le unità, gli incarichi e la riservatezza dell'oggetto. `tenant-internal` esclude gli utenti limitati al portale. `supplier` copre anche la pagina iniziale del portale dei fornitori. Le rotte di accesso dichiarano separatamente credenziali, codice di prima configurazione, secondo fattore, link monouso e stato OIDC. I due gestori di percorsi sconosciuti non leggono dati (`none`).

Le sonde `/healthz` e `/readyz` ignorano le credenziali. Sulle rotte con autenticazione di Regia, quando la richiesta contiene `Authorization`, il server ignora il cookie e rifiuta credenziali assenti, non valide o ripetute. Prima del corpo risolve il membro, i ruoli e i limiti del token. Le transazioni di scrittura dell'organizzazione verificano nuovamente la credenziale e i permessi sulla stessa connessione della modifica. Un diritto perso interrompe la richiesta, un diritto acquisito sarà disponibile dalla richiesta successiva.

### JSON, modifiche parziali ed errori

`internal/platform/strictjson` accetta un solo valore JSON. Le strutture tipizzate rifiutano i campi sconosciuti, anche negli oggetti annidati. I dizionari con chiavi di dominio, come i campi personalizzati, passano alla validazione del modulo.

Nei PATCH il gestore usa `patchField(r, nome)` per distinguere una chiave assente (`patchAbsent`), un valore nullo (`patchNull`) e un valore esplicito (`patchValue`), inclusi `0`, `false` e `""`. Il decodificatore rifiuta chiavi ripetute al primo livello. Il significato della cancellazione dipende dal campo.

| Modifica | Assente | Nullo | Valore esplicito |
| --- | --- | --- | --- |
| `PATCH /api/v1/elements/{id}`, `title` | Mantiene il titolo | Rifiuta con 422 | Valida il titolo, anche se vuoto |
| Stessa rotta, `body_text` | Mantiene il testo | Svuota il testo | Scrive il testo indicato |
| `PATCH /api/v1/demand/requests/{id}`, `estimate_low_cents`, `estimate_high_cents`, `estimate_effort_days` | Mantiene la stima | Applica i controlli di cancellazione della singola stima | Scrive anche lo zero |

Per le stime resta disponibile `clear`. Specificare insieme il campo e il suo nome in `clear` restituisce 422. I vincoli di fase valgono anche per `null`. Gli altri campi conservano le convenzioni del proprio modulo.

Gli errori HTTP di Regia usano `application/problem+json`. Oltre a `status`, `title` e `code`, possono includere `field`, `params` e i dettagli di dominio necessari al client. Per esempio, un gate bloccato conserva la decisione nel corpo del 409. `TestHandlerErrorFormats` impedisce risposte d'errore scritte direttamente nei gestori.

I protocolli OAuth, SCIM e MCP mantengono i rispettivi formati interoperabili. In particolare la registrazione dinamica OAuth accetta le estensioni dei client, SCIM usa `application/scim+json` e MCP gestisce i messaggi JSON-RPC. I webhook dei fornitori ricevono il payload originale, sul quale si verifica la firma.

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
