# Architettura enterprise

## Dalle aree coinvolte alla proposta

In [Analisi](../guide/02-requests.md) la creazione di una vista invia a `POST /api/v1/architecture/diagrams` il tipo `free`, la chiave della richiesta in `ref` e un nodo per applicazione distinta del perimetro attivo. Sono comprese le verifiche e le aree da valutare. Per la differenza tra analisi e lavoro da pianificare vedi [Progetti](projects.md).

La migrazione `0419_diagrammi_proposte.sql` introduce le revisioni in `diagram_revisions` e i riferimenti in `diagram_refs`. Sotto `/api/v1/architecture`, `GET /related-diagrams/{ref}` elenca le viste accessibili collegate al lavoro e `POST /diagrams/{id}/actions` gestisce le operazioni sulla singola vista. In `internal/modules/architecture/proposals.go` le forme locali hanno identificatori distinti. Le frecce proposte restano fuori dal grafo delle dipendenze. La registrazione di un oggetto e l’aggiornamento della proposta condividono transazione e controllo di versione.

**Collaudo.** Segui la [variante del gateway](../guide/09-architecture.md). Dopo il salvataggio verifica che la nuova forma compaia nel confronto e che il catalogo sia invariato. Collega un documento e verifica il rimando nella pagina corrente. Ripristina una versione precedente della vista e verifica che sia stata creata una nuova revisione mantenendo i collegamenti e lo stato corrente del catalogo. Il confronto e la riapertura di una proposta sono coperti da `web/e2e/architecture/arch-proposal.spec.ts`.

## Architettura enterprise (piano, passo 20)

Codice in `internal/modules/architecture` (`ea.go`, `capability.go`, `dependency.go`, `graph.go`, `lifecycle.go`, `diagram.go`, `ea_import.go`, `ea_facts.go`), migrazione `0030_architettura.sql`, API in `internal/api/architecture/architecture_ea.go`, pagine in `web/src/pages/ea/`.

- **API** (tutte sotto `/api/v1/architecture`):
  - capability: `GET/POST /capabilities`, `PATCH /capabilities/{rif}`, collegamenti `POST /capabilities/{rif}/links` con `element_id` e `DELETE /capabilities/{rif}/links/{elemento}`;
  - tipi di relazione: `GET/POST /relation-types`, `PATCH /relation-types/{chiave}`;
  - relazioni: `GET /relations?category=dependency&element=…`, `POST /relations` con `type`, `source`, `target`, `attrs`, `PATCH /relations/{id}` (attributi), `DELETE /relations/{id}`;
  - grafo e impatto: `GET /graph`, `GET /impact/{rif}?direction=dependents|dependencies&depth=N&format=csv`, `GET /profile/{rif}`;
  - ciclo di vita: `PUT /applications/{rif}/time`, `PUT /applications/{rif}/technologies`, `GET/POST /technologies`, `PATCH/DELETE /technologies/{id}`, `GET /rationalization`, `GET/PUT /settings`;
  - diagrammi: `GET/POST /diagrams`, `GET/PUT/DELETE /diagrams/{id}` (`PUT` con `version`: 409 se è cambiata); i C4 si generano solo con `POST /diagrams/c4` (`root_id`, `level`, `name` facoltativo): creare o portare un diagramma a un tipo `c4_*` per altre vie dà 422 `validation.architecture.c4_generate`;
  - catalogo: `GET /catalog/export?format=json` oppure `?format=csv&what=capabilities|dependencies`, `POST /catalog/import?dry_run=true` con `{"kind":"capabilities"|"dependencies","csv":…}` o `{"json":…}`.
  I riferimenti `{rif}` accettano id, chiave (`ARC-12`), codice o nome esatto.
- **Interfaccia:** Governo → Architettura, schede Mappa (`/architecture/map?node=ARC-12`), Capability, Dipendenze, Razionalizzazione, Diagrammi; la pagina di un'applicazione (`web/src/pages/ea/application/`: una scheda per file, ogni voce si salva da sola) e la sezione "Architettura" nel dettaglio di asset e capability.
- **Fatti:** `capability`, `dependents`, `direct_dependents`, `depends_on`, `time`, `end_of_support_days` sull'applicazione; `dependents`, `capability`, `time`, `end_of_support_days` sull'impatto; `max_dependents` sulla richiesta.
- **Test:** `internal/itest/architecture_enterprise_test.go`; modello del grafo e layout in `web/test/eaGraph.test.ts` (`cd web && pnpm test`).
- **Dati di esempio:** `scripts/dev-demo-ea.sh [url]` (lo richiama `dev-demo-data.sh`): capability di una banca, dipendenze tra le 8 applicazioni demo, tecnologie, valutazioni TIME e il diagramma "Canali digitali e pagamenti".
- **Dopo l'aggiornamento:** `regia tenant provision --slug <tenant>` aggiunge tipo capability, tipi di relazione e impostazioni ai tenant esistenti.
