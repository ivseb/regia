# Riservatezza della singola richiesta

Parte della configurazione delegata (terza ondata). Una richiesta, e ciò che ne discende (impatti, lavoro), si può marcare **riservata**, con un elenco di persone e gruppi che la vedono. Non è RLS: la RLS resta l'isolamento tra organizzazioni.

- **Migrazione:** `0167_riservatezza.sql`.
- **Motore:** `internal/engine/visibility/confidentiality.go` (stato, marcatura, filtri), `elements.go` (`CanRead`), `space_access.go` (`SpaceScope.ConfHidden`), `internal/engine/element/query_sort.go` (`VisibleWhere`), `internal/engine/element/links.go`.
- **Contesto della persona:** `internal/platform/db/db.go` (`WithViewer`, `ViewerOf`, `app.viewer`), `internal/api/shared/middleware.go` (lo imposta per sessione e token), `internal/api/shared/swr.go` (`confClass`, chiave delle cache).
- **HTTP:** `PUT /api/v1/elements/{id}/confidential` (`internal/api/elements/elements.go`); il dettaglio dell'elemento porta `confidential`.
- **Interfaccia:** `web/src/pages/elements/Confidentiality.tsx` (sezione «Riservatezza»), `web/src/components/confidentiality.tsx` (etichetta e segno), `web/src/api/confidentialityApi.ts`; aree i18n `riservatezza` e `errors-riservatezza`.
- **Test:** `internal/itest/engine_confidentiality_test.go`, `web/e2e/access/confidentiality.spec.ts`.
- Guida per chi usa Regia: `docs/confidentiality.md`.

## Chi vede una richiesta riservata

Sempre:
- chi l'ha creata (`elements.reporter_id`, `created_by`) e i suoi incarichi sull'elemento (persone, gruppi o unità);
- le persone e i gruppi dell'elenco (`element_visibility`; i gruppi via `member_groups`);
- l'amministratore (`*` o `tenant.admin`) e l'auditor (`audit.read`).

L'auditor la legge senza altro. Chi amministra e non è nel pubblico la apre **d'ufficio** (`engine/confidential_admin.go`). La prima volta che apre la scheda il server risponde `validation.by_admin_reason` con `action: confidential.read`, e il dialogo unico chiede perché. L'apertura resta nella storia della richiesta riservata (`by_admin`, `confidential.read`) e va in riesame a un altro amministratore (`admin_reviews`, pagina Responsabilità). Elenchi, ricerca e conteggi non chiedono la motivazione.

Chi la vede e può modificarla (`element.write`, o il segnalatore finché è in uno stato iniziale), più l'amministratore, la marca e cambia l'elenco (`Service.SetConfidential`). **Smarcare è più stretto** (`confCanRemove`, `can_remove` nel dettaglio): chi l'ha messa (l'attore dell'ultima voce di storia `change = on`), il responsabile dell'elemento (l'assegnatario, o chi ha sull'elemento un ruolo di `correctionRoles`) e l'amministratore. Chi marca resta nell'elenco se altrimenti perderebbe la vista. Ogni cambio scrive l'audit `element.confidential` e la storia (`activities.kind = 'confidential'`, `added.change` = `on`, `list` o `off`).

Non si marca un elemento già riservato da un genitore (errore `validation.confidential_inherited`): si cambia la radice.

## Dati

- `elements.confidential_root_id`: la richiesta marcata da cui l'elemento dipende (l'elemento stesso se è la radice, `null` se non è riservato). Indice parziale `(tenant_id, confidential_root_id) where confidential_root_id is not null`: le riservate sono poche, la colonna nuova non pesa sulle altre righe.
- Mantenuta da due trigger: `elements_conf_root` (alla creazione di un figlio eredita la radice del genitore; al cambio di `parent_id` prende quella del nuovo genitore, e una radice marcata resta tale) e `elements_conf_root_after` (porta ai discendenti la nuova radice). Marcatura e smarcatura aggiornano i discendenti con una CTE ricorsiva in `SetConfidential`.
- `element_visibility` (radice, persona o gruppo): con la RLS del tenant dal ciclo finale della 0001.

## Funzioni SQL (security invoker)

- `conf_can_see(radice, membro)`: la regola qui sopra. `true` se la radice è `null` o se non c'è un membro (lavoro di sistema).
- `conf_viewer()` / `conf_viewer_ok(radice)`: come sopra, con la persona letta da `app.viewer`.
- `conf_hidden_roots(membro)`: le radici che il membro non vede (poche; usa l'indice parziale).
- `member_groups(membro)` resta quella della 0042.

## Come arriva il filtro nel posto più basso

1. **Un elemento solo** (`Service.CanRead`, quindi `Get`, `lockForWrite`, commenti, allegati, storia, transizioni): `confVisible` prima di ogni altro permesso. 404, non 403: non si rivela l'esistenza.
2. **Ricerche e linguaggio di query**: `ScopeOf` calcola una volta per query le radici nascoste (`ConfHidden`) e `visibleWhere` aggiunge `(e.confidential_root_id is null or e.confidential_root_id <> all($nascoste))`. Vale per `Search`, per le sottoquery sulle relazioni (`query_rel.go`) e per ogni modulo che passa dal piano.
3. **SQL scritto a mano dai moduli**: la persona viaggia nella transazione. `db.InTenant` imposta `app.viewer` dal contesto della richiesta (`db.WithViewer`, messo dal middleware per sessione, token API e OAuth/MCP) o, per il lavoro in background fatto per conto di una persona, da `TenantOpts.Member`. Le query dei moduli aggiungono `(x.confidential_root_id is null or conf_viewer_ok(x.confidential_root_id))` (in Go: `engine.ConfOK("x")`). Senza persona (job di sistema, scadenze, importazioni) non filtra nulla.
4. **Notifiche**: `notify.Emit` esclude i destinatari che non la vedono (`canReadSQL`), `notify.List`/`Count` e l'invio delle email escludono le notifiche su richieste che la persona non vede (anche quelle già scritte prima della marcatura).
5. **Cache in memoria** (`internal/api/shared/swr.go`: cruscotto di portafoglio): la chiave contiene la «classe di visibilità» della persona (`confClass`, un hash delle radici nascoste); il rinnovo in background porta il visualizzatore.
6. **Assistente AI e MCP**: gli strumenti (`search`, `query`, `read`) passano da `Search` e `Get`; le fonti della wiki, il contesto della scheda e le richieste simili passano dalle query dei moduli, filtrate come al punto 3.

Il filtro costa una riga di condizione (indice parziale sulla colonna, funzione valutata solo per le righe riservate): nessuna ricorsione a ogni lettura.

## Copertura

| Strada | Dove |
|---|---|
| Lettura, 404 | `CanRead` |
| Ricerca, ⌘K, linguaggio di query, suggerimenti | `visibleWhere`, `query_suggest.go` |
| Elenchi, lista richieste | stessa ricerca |
| Collegamenti (genitore, figli, relazioni) | `links.go` (`confHidden`) e `CanRead` per ogni collegamento |
| Conteggi, anteprima di una condizione | `CountCondition` (via `Get`), cruscotto (piano della query) |
| Graduatoria e portafoglio, roadmap | `portfolio/ranking.go`, `internal/api/planning/planning.go` |
| Cruscotti e rapporti | `report/*.go` |
| Board dei team | `work/board/board_read.go` |
| Nomi di fornitori e applicazioni dentro contratti, incidenti e test di sicurezza | query dei moduli; un test di sicurezza cita solo le applicazioni che chi legge vede |
| Applicazioni che dipendono da quella in crisi, affidamenti ai fornitori, incidenti e change letti da ServiceNow, ambiti delle metriche DORA | query dei moduli |
| Progetto tornato al business | resta il ritorno, con «Voce riservata» al posto del nome (`sendback`) |
| Assegnazione di un lavoro | non si affida a chi non lo può aprire (`validation.assignee_cannot_read`) |
| Notifiche (lista, contatore, nuove, email) | `notify` |
| Casella delle approvazioni | `approval.go` (`Inbox`) |
| Esportazioni (CSV della graduatoria, pacchetti) | query dei moduli |
| Eventi in tempo reale | `internal/api/shared/events.go`: un evento su un elemento riservato arriva solo a chi lo vede; agli altri nulla. Il percorso esce senza identificativi e senza chi ha modificato |
| Finanza (budget, costi, trasferimenti, ore) | la riga resta, con gli importi, perché conta nei totali; chiave, titolo e testi liberi no: `restricted` e «Voce riservata» (`ConfText`, `ConfName`) |
| Fotografia di una campagna | come la Finanza: la riga conta nei totali, senza chiave né titolo |
| Pagine di spazi riservati nella vista di crisi, nelle evidenze e tra i piani di continuità | `CanRead` sulla pagina |
| Ore sul singolo elemento | voci, persone e storia come il report delle ore (`work.HoursOf`); il totale resta intero |
| Ratifica fuori seduta, prenotazioni delle sedute, registro delle automazioni | query dei moduli |
| API e server MCP | middleware + `Search`/`Get` |
| Assistente AI (contesto, wiki) | `internal/ai/*.go` |

I moduli (`internal/modules/*`, `internal/api/*`, `internal/ai/*`) sono stati coperti con lo stesso inserimento della condizione (circa 190 punti: `join elements x on <condizione> and …`, o `x.deleted_at is null and <condizione>`). Una query nuova che restituisce elementi o conteggi a una persona deve fare lo stesso.

## Strade scoperte o dubbie

- **Moduli del catalogo, GRC, DevSecOps, continuità, conoscenza, finanza, connettori, importazioni**: coperti solo dove la query unisce `elements` con `deleted_at` o con un join semplice; le query di aggregazione su tabelle `ext_*` senza `elements` (alcuni cruscotti di finanza e DevSecOps) non filtrano. Le richieste riservate hanno per figli impatti e lavoro: lì il filtro c'è.
- **Webhook** in uscita: sistema, senza persona; mandano ciò che è configurato, titoli compresi.
- **Aggirare il limite di chi smarca**: chi può modificare l'elenco può aggiungervi tutti, e un elemento figlio spostato fuori dal genitore riservato smette di esserlo.
- **Eventi in tempo reale su oggetti che non sono elementi** (una riga di budget, un commento): non si sa di quale elemento parlano, quindi arrivano a tutti; non dicono né chi né che cosa.
- **Wiki personale già generata**: i testi scritti prima della marcatura restano nella wiki di chi li ha ricevuti.
- **Regole di processo e automazioni** con una persona nel contesto: contano ciò che la persona vede (un figlio riservato non conta per chi non lo vede).
- **Titoli nelle chiavi di ricerca o nei campi che puntano a un elemento** (`fields.go`): la risoluzione degli id non è filtrata; le etichette mostrate lo sono (`fields_view.go`).

## Prestazioni

Budget p95 < 100 ms con 1M elementi per tenant: la colonna nuova è `null` per quasi tutte le righe; le ricerche aggiungono al massimo un confronto su una colonna; `conf_hidden_roots` legge solo l'indice parziale. Con molte richieste riservate (migliaia) il calcolo per query sale in proporzione al loro numero: in quel caso conviene passare alla funzione per riga.

## Aggiungere un filtro

```sql
-- una query dei moduli che restituisce elementi a una persona
select ... from elements e
where e.deleted_at is null
  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
```

In Go, nel motore: `visibleWhere` (già usata dal piano); per un solo elemento `CanRead`. Per i job che lavorano per conto di una persona: `db.TenantOpts{Member: …}` o `db.WithViewer(ctx, membro)`.
