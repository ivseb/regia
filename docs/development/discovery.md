# Discovery

Discovery è lo spazio che precede il demand: interviste, documenti e note raccolti da un gruppo ristretto, una Vision, domande, decisioni, analisi e candidati che, quando sono confermati, diventano richieste di demand o un progetto. Serve a chi prepara un'iniziativa prima che esista una richiesta, senza mostrare il materiale grezzo a chi non c'entra. Il modulo Go è piccolo (tipi, controlli, parole chiave): la logica sta nelle rotte `internal/api/discovery/` e nella pagina `web/src/pages/discovery/`. Il demand a cui approda è in [demand.md](demand.md); i progetti in [projects.md](projects.md).

## Codice
- Pacchetto `internal/modules/discovery`:
  - `discovery.go`: tipi `Proposal`, `Task`, `Record`, `Source`; `Valid` (testo non vuoto, UTF-8, senza byte nulli, lunghezza massima); `Proposal.Valid(kind)`; `Proposal.Publication()` (il testo che esce da Discovery); `Hash`;
  - `topics.go`: `Topics`, le parole chiave (massimo 12) estratte in locale dalle fonti, senza chiamare il modello.
- Rotte in `internal/api/discovery/` (tutte sotto `/api/v1/discovery`, un unico gestore `discoveryHTTP` che smista per `action`):
  - `discovery.go`: sessione, elenco, creazione, impostazioni, accesso d'emergenza (`override`), storico;
  - `discovery_edit.go`: archivio, inviti, fonti, note, pubblicazione, contesto;
  - `discovery_publish.go`: da candidato a richiesta di demand (`publish`) e da richiesta a progetto (`project`, `transfer`);
  - `discovery_ai.go`: `POST /discovery/{id}/assist`, analisi con il modello;
  - `discovery_context.go`, `discovery_related.go`: materiale collegato (elementi visibili alla persona, Vision di altre Discovery, codice dei repository, evidenze operative).
- Rotte: `GET|POST /discovery`, `GET|POST /discovery/{id}`, `GET /discovery/{id}/history/{entry}`, `POST /discovery/{id}/assist`.
- Fornitore del modello: `internal/ai/discovery.go` (`Service.Discover`).
- Migrazioni: `0441_discovery.sql` (tabelle e criteri di riga), `0443_navigazione_discovery.sql` (profili di navigazione), `0444_discovery_global_ai.sql` (l'AI segue l'impostazione dell'organizzazione).
- Web: `web/src/pages/discovery/` (`Discovery.tsx`, `Initiatives.tsx`, `Records.tsx`, `Access.tsx`, `Assistant.tsx`, `CompanyEvidence.tsx`, `Guide.tsx`, `model.ts`, `analysis.ts`), rotta `/discovery`. Testi in `web/src/i18n/{it,en}/discovery.ts` e `settings-discovery.ts`.

## Modello
- **Modulo `discovery`:** spento di default (`defaultOff` in `internal/api/shared/modules.go`), con il modulo spento le rotte rispondono 404.
- **Tabelle** (tutte con la sicurezza a livello di riga):
  - `discovery_config`: chi può creare (`creators`) e i repository ammessi;
  - `discoveries`: la Discovery (titolo, obiettivo, proprietario, `rev`, archiviata);
  - `discovery_members`: accesso per persona, `read`, `edit` o `publish`;
  - `discovery_overrides`: accesso d'emergenza dell'amministratore, per sessione;
  - `discovery_sources`: fonti versionate (`interview`, `note`, `document`, `minutes`), con `private`;
  - `discovery_notes`: note versionate di tipo `vision`, `question`, `decision`, `analysis`, `candidate`, con il contenuto come JSON (`Proposal`);
  - `discovery_publications`, `discovery_transfers`: cosa è stato pubblicato come richiesta o trasferito in un progetto;
  - `discovery_summaries`: sintesi per persona e per versione, non condivise;
  - `discovery_gates`: collega ogni approvazione dello stage-gate alla revisione realmente pubblicata;
  - `discovery_reads`: l'ultima revisione vista da ciascuno, per l'avviso «non letto».
- **Accesso di una persona:** `owner`, uno di `read`/`edit`/`publish`, oppure `admin` se ha un accesso d'emergenza valido. Chi non ha accesso riceve 404.
- **Permessi:** nessun permesso `rbac` dedicato. L'amministratore (`tenant.admin`) configura e crea; gli altri creano se sono in `creators`. Pubblicare chiede `element.write`, e usare un'applicazione nei compiti chiede `element.read` con il modulo architettura acceso.

## Regole
- **Solo persone:** la sessione deve essere di un membro `standard` autenticato da browser. Token API e OAuth sono rifiutati. Ogni scrittura porta `tenant` e `rev` e, se `rev` non è quella corrente, risponde 409.
- **Fonti:** titolo fino a 240 caratteri, testo fino a 300 000. Una fonte condivisa (non privata) richiede il consenso esplicito. Una stessa fonte (stesso testo normalizzato, stessa riservatezza) non si duplica. Una fonte privata la legge solo chi l'ha scritta, anche in SQL; non entra in pubblicazioni né in prove condivise.
- **Note:** titolo fino a 160, testo fino a 8000 caratteri, al massimo 80 riferimenti alle evidenze (solo fonti condivise e di quella Discovery). I compiti hanno titolo unico, date valide (la fine non precede l'inizio) e giorni tra 0 e 5000. Una sola Vision per Discovery. Ogni modifica crea una versione nuova; se la versione inviata non è l'ultima, 409.
- **Conferma:** solo chi può pubblicare conferma un candidato e può modificare un candidato già confermato.
- **Gestione:** solo proprietario e amministratore archiviano, ripristinano e invitano. Chi ha il solo accesso `read` non scrive. In una Discovery archiviata si può solo ripristinare o togliere un accesso.
- **Pubblicazione** (`publish`, massimo 20 candidati per volta):
  - serve il consenso, `element.write` e il modulo demand acceso;
  - il candidato deve essere confermato; il testo pubblicato (`Publication`) esclude trascrizioni, citazioni, discussione e membri;
  - ogni candidato dà una sola richiesta di demand; ripubblicandone una versione nuova si aggiorna la stessa richiesta, ma solo se la richiesta non è chiusa o annullata, non ha già un progetto o un'approvazione in corso, e non è stata modificata a mano (confronto con l'impronta registrata);
  - `private` rende la richiesta riservata (`SetConfidential`).
- **Progetto:** `project` crea un progetto dalla richiesta (`proj.FromRequest`); `transfer` porta il contenuto nel brief del progetto già collegato.
- **Accesso d'emergenza** (`override`): solo l'amministratore, con una motivazione di almeno 10 caratteri (massimo 500); dura 15 minuti, è legato alla sessione e finisce nell'audit. Le Vision di altre Discovery non entrano mai nella bozza con l'accesso d'emergenza.
- **AI (`assist`):** segue l'impostazione dell'organizzazione, non c'è un interruttore proprio. L'esplorazione (`explore`) non contatta il modello: ricostruisce l'anteprima del materiale e, all'analisi, rifiuta se le evidenze sono cambiate nel frattempo. Il contesto è quello che la persona già vede: elementi di tipi ammessi in una lista fissa, evidenze scelte per rilevanza, repository confermati sull'applicazione e ammessi dalla configurazione, mai URL o strumenti suggeriti dal testo recuperato. Diritti e appartenenza sono ricontrollati prima e dopo la chiamata. Limiti: al massimo 100 parti e circa 105 000 caratteri per chiamata, timeout 55 secondi. Ogni uso è nell'audit con i token.
- **Repository:** nelle impostazioni si accettano `organizzazione/repository` oppure un URL pubblico GitHub; massimo 100.
- **Navigazione:** il menu segue i permessi e gli incarichi della persona; non c'è un elenco di moduli per gruppo.

## Prove
- Integrazione: `internal/itest/discovery_test.go` (`TestDiscoveryIsolationAndPublication`, `TestDiscoveryBranches`, `TestDiscoveryContextRevocation`) e `internal/api/discovery/discovery_context_test.go`.
- Browser (`web/e2e/discovery`): `discovery.spec.ts`, `guided-draft.spec.ts`, `brief.spec.ts`, `brief-generation.spec.ts`, `brief-scan.spec.ts`, `project-brief.spec.ts`.
