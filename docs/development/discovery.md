# Discovery

Discovery è lo spazio che precede il demand: interviste, documenti e note raccolti da un gruppo ristretto, un documento a parti con scelte e cose che servono, e bozze che, una volta rilette, diventano richieste di demand o un progetto. Serve a chi prepara un'iniziativa prima che esista una richiesta, senza mostrare il materiale grezzo a chi non c'entra. Il modulo Go è piccolo (tipi, controlli, parole chiave): la logica sta nelle rotte `internal/api/discovery/` e nella pagina `web/src/pages/discovery/`. Il demand a cui approda è in [demand.md](demand.md); i progetti in [projects.md](projects.md).

## Codice
- Pacchetto `internal/modules/discovery`:
  - `discovery.go`: tipi `Proposal`, `Task`, `Record`, `Source`; `Valid` (testo non vuoto, UTF-8, senza byte nulli, lunghezza massima); `Proposal.Valid(kind)`; `Proposal.Publication()` (il testo che esce da Discovery); `Hash`;
  - `notebook.go`: il quaderno, cioè cose da capire (`Topic`), piste (`Lead`) e dati di una fonte (`Material`);
  - `document.go`: il documento, cioè scelte (`Decision`), cose che servono (`Need`) e testi precedenti (`TopicVersion`);
  - `picture.go`: il quadro, cioè la pagina scritta dal modello (`PictureContent`), le scelte delle persone (`applyMarks`) e il testo da dare alle conversazioni (`PictureText`);
  - `topics.go`: `Passages`, i passaggi di un testo che toccano certe parole, e `Topics`, le parole chiave (massimo 12) estratte in locale dalle fonti, senza chiamare il modello.
- Rotte in `internal/api/discovery/` (tutte sotto `/api/v1/discovery`, un unico gestore `discoveryHTTP` che smista per `action`):
  - `discovery.go`: sessione, elenco, creazione, impostazioni, accesso d'emergenza (`override`), storico;
  - `discovery_edit.go`: archivio, inviti, fonti, note, pubblicazione, contesto;
  - `discovery_notebook.go`, `discovery_files.go`: azioni sulle voci del quaderno, ricerca nel materiale, caricamento dei file;
  - `discovery_document.go`: scelte e cose che servono;
  - `discovery_publish.go`: da candidato a richiesta di demand (`publish`) e da richiesta a progetto (`project`, `transfer`);
  - `assistant_edit.go`: lettura di una fonte, decisione sulle proposte, impostazioni dell'AI;
  - `picture.go`: il quadro in background; `picture_edit.go`: ciò che una persona ne fa (segnare, decidere, chiedere, portare nel documento);
  - `reader.go`: le letture in background; `lookup.go`: le ricerche nel codice in background; `lease.go`: il rinnovo della prenotazione, che dura 90 secondi perché un lavoro interrotto da un riavvio riparta subito;
  - `discovery_ai.go`, `assist_work.go`, `assist_docs.go`: `POST /discovery/{id}/assist`, cioè domande (`ask`), riordino (`tidy`) e preparazione di un incontro (`prepare`);
  - `discovery_context.go`, `discovery_related.go`: ciò che Regia sa dell'azienda, con i permessi di chi chiede.
- Rotte: `GET|POST /discovery`, `GET|POST /discovery/{id}`, `GET /discovery/{id}/history/{entry}`, `POST /discovery/{id}/assist`, `GET /discovery/{id}/suggestions`, `GET /discovery/{id}/chats`, `GET|DELETE /discovery/{id}/chats/{chat}`.
- Lavoro con il modello: `internal/ai/discovery` (`read.go` la lettura, `quote.go` il riscontro delle citazioni, `picture.go` il quadro, `work.go` riordino e incontri, `ask.go` le domande, `code.go` e `codebox.go` l'indagine sul codice), sopra `internal/ai/session.go`. La chat generale legge le Discovery con lo strumento `discovery` (`internal/ai/tools/discovery.go`). Il codice arriva da `internal/modules/devsecops/connectors/github` (`ReadSnapshot`).
- Migrazioni: `0441_discovery.sql` (tabelle e criteri di riga), `0443_navigazione_discovery.sql` (profili di navigazione), `0444_discovery_global_ai.sql` (l'AI segue l'impostazione dell'organizzazione), `0584_discovery_notebook.sql` (quaderno), `0585_discovery_document.sql` (documento; porta Vision, domande, decisioni e analisi della forma precedente fra le cose da capire e le note, con le loro versioni), `0586_discovery_assistant.sql` (letture, proposte, conversazioni, spesa), `0587_discovery_lookups.sql` (ricerche nel codice), `0621_discovery_creators.sql` (chi può creare), `0622_discovery_picture.sql` (il quadro).
- Web: `web/src/pages/discovery/` (`Discovery.tsx` smista; `Workspace.tsx` è la cornice della Discovery aperta; `NowPage.tsx`, `PicturePanel.tsx` con `Picture*.tsx` (il quadro), `TopicPage.tsx`, `MaterialPage.tsx`, `SourcePage.tsx`, `MeetingPage.tsx` sono le pagine del quaderno; `DocumentPage.tsx` e `DocumentTopic.tsx` il documento, `documentExport.ts` il file Word; `RequestPage.tsx` una bozza di richiesta con il suo esito; `today.ts` la logica senza React; `SourceBody.tsx`, `Findings.tsx` e `Finding.tsx` ciò che esce da un testo; `TidyPanel.tsx`, `ProposedQuestions.tsx`; `Lookups.tsx`, `LookupForm.tsx`, `LookupPage.tsx` la ricerca nel codice; `Guide*.tsx` la chat; `Begin.tsx`, `ReadAll.tsx` e `QuickAsk.tsx` i primi passi; `AssistantSettings.tsx`; `assistant.ts` e `quotes.ts` la loro logica; `Access.tsx`, `model.ts`), rotta `/discovery`. Testi in `web/src/i18n/{it,en}/discovery.ts`, `discovery-notebook.ts`, `discovery-document.ts`, `discovery-assistant.ts`, `discovery-picture.ts` e `settings-discovery.ts`.

## Modello
- **Modulo `discovery`:** spento di default (`defaultOff` in `internal/api/shared/modules.go`), con il modulo spento le rotte rispondono 404.
- **Tabelle** (tutte con la sicurezza a livello di riga):
  - `discovery_config`: chi può creare (`creator_mode`: `requests`, chi può aprire una richiesta, o `chosen`) e i repository ammessi; `discovery_creators`: le persone, i gruppi e i reparti scelti;
  - `discoveries`: la Discovery (titolo, obiettivo, proprietario, `rev`, archiviata);
  - `discovery_members`: accesso per persona, `read`, `edit` o `publish`;
  - `discovery_overrides`: accesso d'emergenza dell'amministratore, per sessione;
  - `discovery_sources`: fonti versionate (`interview`, `note`, `document`, `minutes`), con `private`;
  - `discovery_topics`, `discovery_leads`: cose da capire e piste, con una pista che può nascere da un'altra; `editor_id` è chi le ha cambiate per ultimo;
  - `discovery_materials`: i dati di una fonte (persone, data, domande, argomento, file originale, incontro a cui appartiene la trascrizione);
  - `discovery_topic_versions`: i testi precedenti di una cosa da capire;
  - `discovery_decisions`, `discovery_needs`: le scelte con le idee a confronto e le cose che servono, legate a una cosa da capire;
  - `discovery_notes`: bozze di richiesta versionate (`candidate`), con il contenuto come JSON (`Proposal`);
  - `discovery_publications`, `discovery_transfers`: cosa è stato pubblicato come richiesta o trasferito in un progetto;
  - `discovery_readings`: la lettura di una versione di una fonte (chiesta, in corso, fatta, non riuscita); `discovery_suggestions`: le proposte uscite, con la frase citata e chi le ha accettate o scartate;
  - `discovery_pictures`: il quadro, uno per Discovery, con le versioni delle fonti da cui è stato scritto; `discovery_picture_marks`: che cosa una persona ha deciso di una sua voce, con la copia della voce;
  - `discovery_lookups`: le domande al codice, con repository, commit, risposta e prove; la risposta è anche una fonte comune di tipo `code`;
  - `discovery_chats`, `discovery_messages`: le conversazioni, leggibili solo da chi le ha scritte;
  - `discovery_uses`: quanto è costato ogni uso dell'AI, per il limite del mese;
  - `discovery_gates`: collega ogni approvazione dello stage-gate alla revisione realmente pubblicata;
  - `discovery_reads`: l'ultima revisione vista da ciascuno, per l'avviso «non letto».
- **Accesso di una persona:** `owner`, uno di `read`/`edit`/`publish`, oppure `admin` se ha un accesso d'emergenza valido. Chi non ha accesso riceve 404.
- **Permessi:** nessun permesso `rbac` dedicato. L'amministratore (`tenant.admin`) configura (`GET|PUT /api/v1/discovery/settings`) e crea; per gli altri risponde `discovery_can_create`. Pubblicare chiede `element.write`, e usare un'applicazione nei compiti chiede `element.read` con il modulo architettura acceso.

## Regole
- **Solo persone:** la sessione deve essere di un membro `standard` autenticato da browser. Token API e OAuth sono rifiutati. Ogni scrittura porta `tenant` e `rev` e, se `rev` non è quella corrente, risponde 409.
- **Fonti:** titolo fino a 240 caratteri, testo fino a 300 000. Una fonte condivisa (non privata) richiede il consenso esplicito. Una stessa fonte (stesso testo normalizzato, stessa riservatezza) non si duplica. Una fonte privata la legge solo chi l'ha scritta, anche in SQL; non entra in pubblicazioni né in prove condivise.
- **Quaderno:** ogni voce ha la sua `rev` e chi la salva non tocca la `rev` della Discovery: due persone possono lavorare insieme su voci diverse. Se la voce è cambiata nel frattempo il server risponde 409 e il web fa scegliere quale testo tenere. Una fonte si elimina o cambia visibilità solo per mano di chi l'ha scritta (o con l'accesso d'emergenza); passarla al gruppo richiede il consenso.
- **Documento:** il testo di una cosa da capire arriva a 32 000 caratteri e cita solo fonti comuni: un riferimento a una fonte personale o eliminata si toglie al salvataggio. A schermo e nel file Word una fonte si chiama con area e data, mai con il nome delle persone. Una scelta ha da due a sei idee e una può essere quella presa, con chi e quando; finché è aperta l’argomento risulta «Da decidere». La prende chi può modificare.
- **Bozze di richiesta:** titolo fino a 160, testo fino a 8000 caratteri, al massimo 80 riferimenti alle evidenze (solo fonti condivise e di quella Discovery). I compiti hanno titolo unico, date valide (la fine non precede l'inizio) e giorni tra 0 e 5000. Ogni modifica crea una versione nuova; se la versione inviata non è l'ultima, 409.
- **Conferma:** solo chi può pubblicare conferma un candidato, di solito mandandolo (`publish` con la `version` che ha riletto: se il testo è cambiato risponde 409), e può modificare un candidato già confermato.
- **Gestione:** solo proprietario e amministratore archiviano, ripristinano e invitano. Chi ha il solo accesso `read` non scrive. In una Discovery archiviata si può solo ripristinare o togliere un accesso.
- **Pubblicazione** (`publish`, massimo 20 candidati per volta):
  - serve il consenso, `element.write` e il modulo demand acceso;
  - il candidato deve essere confermato, o confermato con l’invio; il testo pubblicato (`Publication`) esclude trascrizioni, citazioni, discussione e membri;
  - ogni candidato dà una sola richiesta di demand; ripubblicandone una versione nuova si aggiorna la stessa richiesta, ma solo se la richiesta non è chiusa o annullata, non ha già un progetto o un'approvazione in corso, e non è stata modificata a mano (confronto con l'impronta registrata);
  - `private` rende la richiesta riservata (`SetConfidential`).
- **Progetto:** `project` crea un progetto dalla richiesta (`proj.FromRequest`); `transfer` porta il contenuto nel brief del progetto già collegato.
- **Accesso d'emergenza** (`override`): solo l'amministratore, con una motivazione di almeno 10 caratteri (massimo 500); dura 15 minuti, è legato alla sessione e finisce nell'audit. I testi di altre Discovery non entrano mai nella bozza con l'accesso d'emergenza.
- **AI, regole comuni:** segue l'impostazione dell'organizzazione e ogni funzione si può spegnere da sola (`discovery_read`, `discovery`, `discovery_code`). Il testo recuperato è materiale, mai istruzioni; ciò che il modello propone lo salva una persona. Diritti e appartenenza sono ricontrollati prima e dopo la chiamata. Ogni uso è nell'audit con i token e in `discovery_uses` con il costo: prima di ogni chiamata la stima deve stare nel limite del mese (`ai_limit`, 50 dollari all'inizio) e in quello dell'organizzazione.
- **Lettura:** una versione di una fonte comune si legge una volta sola. È chiesta da chi modifica oppure automatica (`reader_id`, a nome di chi l'ha accesa); una nota o un incontro aspettano due minuti dall'ultima modifica. Una proposta resta solo se la frase citata si ritrova nel testo. Accettarla aggiunge la frase a ciò che si sa o crea la pista; annullare la toglie. Rileggendo non si ripropone ciò che è stato già deciso. Le fonti personali non si leggono mai.
- **Quadro:** si scrive quando qualcuno che modifica lo chiede, dopo avere letto i testi comuni mancanti, oppure da solo se la lettura automatica è accesa e il materiale nuovo ha più di tre minuti. Uno alla volta per istanza. Fino a 160 000 caratteri i testi entrano interi; oltre, ogni testo entra con i punti usciti dalla lettura e lo spazio che resta va ai testi più ricchi. Se nemmeno i punti ci stanno (`fitPoints`), il modello ne riceve la frase senza le parole esatte e, se serve ancora, solo i primi di ogni testo. Una voce resta solo se le righe che cita esistono; un disaccordo vuole due versioni, una deduzione almeno due indizi, e una deduzione è sempre dichiarata come tale. Le scelte delle persone valgono più del modello: una correzione, un «ha senso», uno scarto o una decisione restano anche se la riscrittura non riprende la voce. Se una fonte viene tolta o torna personale, ciò che veniva da lì sparisce subito, riassunto compreso.
- **Chat generale:** vede le Discovery solo in una sessione da browser e solo quelle di chi chiede, con gli stessi criteri di riga; mai le note personali. Token, MCP e le altre funzioni dell'AI non hanno lo strumento.
- **Servizio AI che non risponde:** una lettura o una ricerca che non è ancora costata niente torna `asked` con `error` = `ai.provider_down` e `lease` come prossimo tentativo, due minuti dopo; il tentativo non conta e dopo tre giorni si chiude. Se è già costata qualcosa si chiude subito, per non spendere due volte da sola.
- **Domande:** la conversazione nuova conserva il consenso, la scelta sulle note personali e quella sui dati aziendali. Se il materiale supera 120 000 caratteri si leggono i passaggi pertinenti, e la risposta lo dice. Le citazioni sono ricontrollate sul testo.
- **Ricerca nel codice:** una alla volta per istanza, perché tiene in memoria il testo dei repository; al massimo tre repository, nove giri e mezz’ora, coda compresa. Le prove che non corrispondono a una riga letta si scartano. Una risposta non si riscrive e non si nasconde: si elimina.
- **Repository:** nelle impostazioni si accettano `organizzazione/repository` oppure un URL pubblico GitHub; massimo 100.
- **Navigazione:** il menu segue i permessi e gli incarichi della persona; non c'è un elenco di moduli per gruppo.

## Prove
- Integrazione: `internal/itest/discovery_test.go` (`TestDiscoveryIsolationAndPublication`, `TestDiscoveryBranches`, `TestDiscoveryContextRevocation`), `internal/itest/discovery_notebook_test.go`, `discovery_document_test.go` (con il trasferimento dalla forma precedente), `discovery_assistant_test.go`, `discovery_lookup_test.go`, `discovery_picture_test.go` e `internal/api/discovery/discovery_context_test.go`.
- Unitarie del web: `web/test/discoveryNotebook.test.ts`, `discoveryPicture.test.ts`.
- Browser (`web/e2e/discovery`): `first-steps.spec.ts`, `notebook.spec.ts`, `document.spec.ts`, `assistant.spec.ts`, `picture.spec.ts`, `discovery.spec.ts`, `guided-draft.spec.ts`, `brief.spec.ts`, `brief-generation.spec.ts`, `brief-scan.spec.ts`, `project-brief.spec.ts`.
