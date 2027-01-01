# Regole per chi scrive codice in Regia

Queste regole valgono per le persone e per gli agenti (Codex, Claude e altri). Leggile prima di toccare il codice: la CI ne controlla una parte e chi rivede il codice controlla il resto. Il quadro d'insieme è in [docs/architecture.md](docs/architecture.md).

## Lingua

- **Commenti e documentazione in italiano.** Un commento spiega *perché* il codice fa quello che fa, o un vincolo che dal codice non si vede.
- **Tutto il resto in inglese:** nomi di file e cartelle, pacchetti, tipi, funzioni, variabili, costanti, tabelle e colonne, percorsi delle API, chiavi dei cataloghi i18n, codici d'errore, azioni del registro, nomi dei test.
- **I testi che l'utente legge** stanno solo nei cataloghi `web/src/i18n/{it,en}/` (frontend) e `internal/platform/i18n` (backend), mai scritti nel codice. Ogni nuova chiave va in entrambe le lingue.
- Il glossario dei termini di dominio è in `web/src/i18n/GLOSSARIO.md`: usa quei termini, non sinonimi.

## Commenti

- Niente storia interna nei commenti: non citare ondate, sigle di proposte o di valutazioni (`G12`, `F84`, `K1`, «ondata 3», «proposta 9»), sessioni, agenti o file che non sono nel repository. La storia sta in git. Ondate, sigle, verifiche di usabilità e rimandi `§` a documenti che non ci sono li controlla `scripts/check-comments.mjs` (in `make vet` e in CI); un caso legittimo si segna con `history-ok: motivo` nel commento.
- Niente codice commentato, niente `TODO` senza una issue collegata.
- Un commento che ripete il nome della funzione non serve: toglilo.

## Dove va il codice

| Strato | Cartella | Cosa contiene | Non contiene |
|---|---|---|---|
| Comandi | `cmd/regia`, `cmd/regia-ci` | avvio, opzioni da riga di comando | regole di dominio |
| HTTP | `internal/api` | instradamento, decodifica, permessi, risposte (DTO) | SQL nuovo: va nel modulo |
| Moduli | `internal/modules/<area>` | regole e query di un'area (demand, risk, devsecops, …) | dettagli HTTP |
| Nucleo | `internal/engine` | elementi, processi, approvazioni, notifiche: ciò che serve a tutti i moduli | codice di un solo modulo |
| Piattaforma | `internal/platform` | database, autenticazione, permessi, audit, i18n, configurazione | regole di dominio |
| Web | `web/src` | interfaccia React | regole che decidono permessi o stati (le decide il server) |

- Le dipendenze vanno in un solo senso: `cmd → api → modules → engine → platform`. Un modulo non importa `internal/api`; il nucleo non importa i moduli.
- `make lint` blocca l'SQL nuovo in `internal/api` (`scripts/check-api-sql.mjs`): i file rimasti, con il numero massimo di chiamate e il motivo, sono in `scripts/api-sql-allowlist.json`, e i massimi possono solo scendere.
- Prima di scrivere una funzione di utilità cerca se esiste già. In Go: `internal/platform/sqlval` (`Nullable`, `NullableTrim`, `Deref`), `internal/platform/clip` (tagli di testo). Nel web: `web/src/http.ts` (`q`, `queryString`), `web/src/lib/` (`useDebounced`, `daysSince`), `web/src/i18n/format.ts` (date, numeri, durate), `web/src/routeSearch.ts` (`searchText`, `searchFlag`). Non duplicare `nullable`, `deref`, formattazioni di date e durate, debounce.
- Strumenti di sviluppo e misura (`internal/devtools`, `internal/bench`, i comandi `regia dev` e `regia bench`) non entrano nel binario di produzione: si compilano solo con il tag `devtools` (`make build-dev` produce `bin/regia-dev`; prove e e2e che li usano passano `-tags devtools`).

## Dimensioni

- Funzioni Go: al più 80 righe e complessità ciclomatica 20 per il codice nuovo (il linter lo controlla). Se serve di più, dividi in passi con un nome.
- Componenti React: un file, un componente principale; oltre 300 righe estrai i pezzi.
- Un file non mescola aree diverse.

## Database e migrazioni

- Ogni modifica allo schema è una nuova migrazione in `migrations/`, numerata e con nome in inglese (`0450_risk_owner_index.sql`). Una migrazione distribuita non si modifica più.
- Ogni tabella di un'organizzazione ha `tenant_id`, la chiave primaria che lo comprende e `select enable_tenant_rls('<tabella>')`.
- Ogni chiave esterna verso tabelle grandi (`members`, `elements`, `services`) ha il suo indice.
- Le query usano parametri (`$1`), mai stringhe concatenate con dati dell'utente.

## Permessi e sicurezza

- Il server decide sempre: permessi, visibilità e riservatezza si controllano nel backend anche se l'interfaccia nasconde il pulsante.
- Chi amministra l’organizzazione (`tenant.admin`) può intervenire d’ufficio. Quando il ruolo ordinario non basta per l’azione, servono motivazione e traccia nel registro. La sola lettura segue [le regole di accesso amministrativo](docs/admin-ex-officio.md). L’apertura di una richiesta riservata o di una Discovery a cui non si partecipa viene registrata senza chiedere il motivo.
- Segreti, token e dati personali reali non entrano nel repository, nei test, nei log o nei messaggi di commit.

## Frontend

- Le chiamate al server passano da `call<T>()` di `web/src/http.ts`, raccolte in un file `web/src/api/<area>Api.ts`; lo stato del server si legge con react-query.
- Nella radice di `web/src` stanno solo l'ossatura dell'applicazione (avvio, router, guscio, sessione, `http.ts`) e i fogli di stile. Una pagina va in `web/src/pages/<area>/`, con accanto i modelli e gli aiuti che servono solo a quell'area; un pezzo di interfaccia usato da più aree in `web/src/components/`; una funzione generica senza interfaccia in `web/src/lib/`.
- Niente sezioni vuote: una sezione senza contenuto né azioni non si mostra; un dato si modifica dove si legge.
- Accessibilità: ogni controllo ha un'etichetta; i colori passano il controllo di contrasto dei temi.

## Prove

- Unitarie accanto al codice (`*_test.go`, `web/test/*.test.ts`); d'integrazione con il database in `internal/itest`; dal browser in `web/e2e/<area>/`.
- Ogni correzione di un difetto porta una prova che senza la correzione fallisce.
- In locale si lanciano solo le prove mirate, una alla volta; la suite completa gira su GitHub a ogni push.

## Prima di ogni commit

```bash
make check
```

esegue formattazione, linter (Go e web), controllo dei tipi, prove unitarie del web e controllo dei cataloghi. Poi lancia le prove mirate di ciò che hai toccato.

- Messaggi di commit in italiano, all'imperativo o descrittivi del risultato, senza `@` e senza citare agenti o strumenti.
- Un commit fa una cosa; un rinomina o uno spostamento sta in un commit a parte, senza altre modifiche.
