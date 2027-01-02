# Requisiti e gate di rilascio

## Requisiti, verifica, deroghe e gate di rilascio (sdlc.md §10, passi 5 e 6)

- **Matrice di una richiesta o di un impatto:**
  - `GET /api/v1/elements/{chiave}/requirements?team=&category=&status=`: colonne (impatti), righe (requisiti) con le celle allineate, riepilogo con i fatti e i requisiti mancanti, team e categorie per i filtri, `can.create`;
  - `GET /api/v1/elements/{chiave}/requirements.csv?…`: stessa matrice in CSV (`;` e BOM);
  - `POST /api/v1/elements/{chiave}/requirements` con `{"title", "text", "category", "scope": "project" | "application", "impact", "verification_method": "manual" | "evidence", "verification_check", "verification_criterion", "verifier_team" | "verifier_role"}`;
  - `POST /api/v1/elements/{chiave}/requirements/baseline` con `{"catalog"}` → `{"created": [...]}`.
- **Il requisito:**
  - `GET /api/v1/requirements/{chiave}`: dati e origine, celle con i permessi dell'attore (`ready`, `verify`, `exception`, `why_not`), verifiche firmate, deroghe, impostazioni;
  - `PATCH /api/v1/requirements/{chiave}`: categoria e criterio di verifica, solo da proposto o accettato (titolo e testo con `PATCH /api/v1/elements/{id}`);
  - `POST /api/v1/requirements/{chiave}/cells/{impatto}/ready` con `{"note"}`;
  - `POST /api/v1/requirements/{chiave}/cells/{impatto}/verify` con `{"outcome": "verified" | "rejected", "note", "links", "attachments": [id], "evidence_element"}`;
  - le fasi (Accetta, Non applicabile, Riapri) con `POST /api/v1/elements/{id}/transitions`.
- **Requisiti dai questionari:** una regola di derivazione `kind: "requirement"` crea un requisito vero con origine `questionnaire` (accanto a `prescription`, `catalog`, `manual`).
  - Durante la compilazione i requisiti sono «proposti» nella valutazione (tabella `review_requirement_proposals`, allineata a ogni salvataggio delle risposte: la proposta non più derivata sparisce se non è ancora diventata requisito).
  - Alla chiusura (`FromReview`, stesso gancio delle prescrizioni) con esito favorevole o con prescrizioni nascono i requisiti: di applicazione se la valutazione è di un impatto, di progetto se è della richiesta; verificatore il team della valutazione; relazione «nasce da» verso la valutazione; avvisi ai responsabili come per gli altri. Con esito non favorevole non nasce niente.
  - Idempotenza: una regola genera un solo requisito per valutazione (indice univoco su `review_id` + `rule_key`, `ext_requirement.rule_key`).
  - Le prescrizioni accettate restano a parte (origine `prescription`) e le prescrizioni già create dalle regole `requirement` prima di questa modifica non si convertono. Migrazione `0075`.
- **Inbox dei verificatori:** `GET /api/v1/requirements/inbox` → `{"items": [...]}`.
- **Deroghe:**
  - `POST /api/v1/requirements/{chiave}/exceptions` con `{"impacts", "reason", "risk_level", "expires_on", "compensating", "submit"}` (di default chiede subito l'approvazione);
  - `GET` e `PATCH /api/v1/exceptions/{chiave}` (modifica solo in bozza, chi l'ha chiesta);
  - decisioni con `POST /api/v1/approvals/steps/{id}/decision`; chi ha chiesto riceve 403.
- **Gate di rilascio:** `GET /api/v1/release-gate?application=CODICE&request=DEM-12` → `{"allowed", "application", "impacts": [{"impact", "request", "phase", "summary"}], "reasons", "checked_at"}`. Serve `release.read` (ruolo «Pipeline di rilascio»); con un token:
  ```bash
  curl -H "Authorization: Bearer myt_…" "https://<host>/api/v1/release-gate?application=FE&request=DEM-12"
  ```
  Ogni chiamata finisce nell'audit (`release_gate.check`).
- **Configurazione** (scrittura con `requirements.admin`, che chi ha `process.admin` ha per implicazione; lettura con `element.read`):
  - `GET /api/v1/requirement-config`: cataloghi, impostazioni, politica delle deroghe, unità che possono verificare, ruoli;
  - `PUT /api/v1/requirement-config/settings` con `{"risk_levels": [{"key", "name", "score"}], "max_exception_days", "expiry_notice_days"}`;
  - `PUT /api/v1/requirement-config/exception-policy` con `{"rules": [{"when": {"risk_lte": 2}, "steps": [{"approvers": [{"role": "requirement_verifier"}]}]}]}`;
  - cataloghi: `GET /api/v1/requirement-config/catalogs/{chiave}`, `PUT` e `DELETE …/draft`, `POST …/publish`, `POST /api/v1/requirement-config/catalogs/validate` con `{"definition"}`;
  - anteprima di una condizione: `POST /api/v1/requirement-config/preview` con `{"condition", "scope": "application" | "project"}`;
  - export e import: `GET /api/v1/requirement-config/export`, `POST /api/v1/requirement-config/import?publish=true` (formato `regia.requirements/v1`).
- **Regole di processo:** azioni `apply_baseline` (`ref` = catalogo), `sync_requirements` (sull'impatto), `requirement_stage` e `exception_stage`; controllo dei gate `requisiti_rilascio`.
- **Approvazioni:** soglie `risk_lte` e `risk_gt` nelle politiche; `approval.OpenSubjectWith` sceglie la regola sui fatti indicati; `approval.SeparateRequester(soggetto)` impedisce a chi chiede di decidere.
- **Job:** `regia serve` controlla ogni ora le scadenze delle deroghe (`requirements.RunExpiry`).
- **Pagine:** scheda `?scheda=requisiti` della richiesta e dell'impatto, `/requirements` (da verificare), `/settings/requirements`.
- **Dopo l'aggiornamento:** `regia tenant provision --slug <tenant>` crea tipi, ruoli, processi e, la prima volta, il pacchetto di partenza. Le richieste e gli impatti già avviati restano sulla loro versione di processo: senza migrazione non hanno la regola delle baseline né il gate di rilascio (le baseline si applicano anche a mano).
- **Dati di esempio:** `scripts/dev-demo-requirements.sh [url]`, richiamato da `dev-demo-data.sh`.

## Verifica in blocco e azioni in blocco (ondata 4, C9)

Per i test di sicurezza pianificati (vedi `docs/security-testing.md`).

- **Metodi di verifica nuovi:** `pentest` e `audit` oltre a `manual` ed `evidence` (migrazione `0332` estende il vincolo di `ext_requirement.verification_method`). Il `check` vale solo per `evidence`; il catalogo ammette i quattro metodi.
- **Verifica dal test:** `POST /api/v1/security-tests/{ref}/verify` con `{"methods": ["pentest"], "applications": [], "work_packages": [], "exclude": ["REQ-12"], "note": "", "dry_run": true}`.
  - Solo a test concluso e con esito diverso da `non_superato`. I metodi predefiniti sono il tipo del test, solo per `pentest` e `audit`; per DAST e revisione del codice vanno indicati.
  - Le celle sono quelle dei work package del progetto del test e quelle delle applicazioni del test, in stato `open` o `to_verify`, con requisito accettato.
  - Una cella con un rilievo aperto del test che cita il requisito, sulla stessa applicazione, è respinta (verifica `rejected`, scritta una volta sola).
  - Verificata: avanzamento `verified`, verifica firmata (sha256) con `method = automatic`, `collector = security_test`, `evidence_element_id` = il test.
  - Permesso: ruolo `requirement_verifier` sul requisito, `security_test_owner` sul test, o chi amministra d'ufficio con motivazione (intestazione di motivazione e audit d'ufficio). Separazione dei compiti per cella: chi ha realizzato non verifica (`sod`); gli altri esclusi hanno `not_verifier` o `excluded`.
  - Risposta: `{"dry_run", "verified": [], "rejected": [{"requirement", "finding"}], "skipped": [{"reason", "detail"}], "counts", "applications": [{"application", "verified", "rejected", "skipped"}], "message", "by_admin"}`. Un solo audit `requirement.bulk_verified` con i conteggi.
- **Azioni in blocco:** `POST /api/v1/elements/{ref}/requirements/bulk` con `{"action": "accept" | "ready" | "verify", "filter": {"applications": [], "work_packages": [], "methods": [], "stages": [], "with_requests": false}, "note": "", "link": "", "exclude": [], "dry_run": true}`; `ref` è una richiesta, un impatto, un progetto o un work package. Con `with_requests` un progetto comprende anche i requisiti rimasti sulle richieste da cui è nato, tra quelle che chi agisce può leggere.
  - `accept` fa la transizione «Accetta» del requisito proposto (ruolo `requirement_owner`, o l'amministratore d'ufficio); `ready` passa a `to_verify` le celle aperte (come l'azione singola: responsabile, realizzatore o chi scrive).
  - `verify` (`bulk_verify.go`) firma una verifica positiva per ogni cella `to_verify` di cui la persona è verificatrice, con la stessa firma della verifica singola. La nota è obbligatoria ed è l'evidenza; `link` è facoltativo. Restano fuori le celle che ha realizzato lei o il suo team (`sod`), quelle di cui non è verificatrice (`not_verifier`) e quelle il cui metodo chiede una prova precisa: un test di sicurezza (`needs_test`) o un controllo automatico (`needs_check`). Chi realizza riceve un avviso solo, con il numero di requisiti.
  - Ogni riga passa gli stessi controlli dell'azione singola; le altre restano ferme con il motivo. Audit `requirement.bulk_accept`, `requirement.bulk_ready` e `requirement.bulk_verify`.
  - `GET /api/v1/elements/{ref}/requirements/bulk` (`?with_requests=true`) → `{"accept", "ready", "verify"}`: quante righe chi guarda può trattare con ogni azione (`bulk_counts.go`). L'interfaccia mostra solo i pulsanti con qualcosa da fare; sul progetto i pulsanti valgono per tutte le origini insieme.
- **Rilievi dei test:** la regola del gate `vulnerabilities` conta solo le CVE dei report dei servizi: i rilievi manuali (senza servizio né versione) non entrano. La regola `security_test` (`devsecops/gate_sectest.go`) li conta per applicazione.
