# Knowledge

## Knowledge: documenti (piano, passo 19)

Disegno, decisioni e API: [replica/knowledge.md](../../replica/knowledge.md).

- **Modulo:** `internal/modules/knowledge` (spazi, pagine, versioni e diff, blocchi, template, documenti controllati, ricerca, collegamenti); API in `internal/api/knowledge.go` (`/api/v1/kb/...`); migrazione `0026_knowledge.sql`.
- **Accesso per spazio** nel motore (`internal/engine/space_access.go`): spazi aperti o riservati (`spaces.settings.access`), ruoli assegnati sullo spazio con `role_assignments.space_id` (persone o gruppi). Vale per lettura, query e palette, collegamenti, notifiche e scrittura.
- **Pacchetto di partenza** (`knowledge.Provision`, anche con `regia tenant provision`): tipo `page`, ruoli `doc_reviewer` e `doc_approver`, relazione `documents`, politica di approvazione della fase «In revisione» (revisori, poi approvatori), processo «Documento controllato», template runbook, ADR, policy, verbale e guida.
- **Job:** promemoria delle revisioni periodiche ogni ora (`RunReminders`), notifica `document` 14 giorni prima della scadenza.
- **Query:** `tipo: page spazio: DOC testo`, `fase: Approvata`, `revisione: +30g`.
- **Interfaccia:** Governo → Documenti (`/documenti`), spazio `/documenti/spazi/DOC?q=`, impostazioni `/documenti/spazi/DOC/impostazioni`, pagina `/documenti/DOC-12` con `?vista=modifica`, `?vista=storia&da=2&a=3` e `?approvata=true`; `/e/DOC-12` porta alla pagina. Nel dettaglio di ogni elemento c'è «Documenti collegati» (`web/src/pages/KnowledgeSections.tsx`). Markdown esteso in `web/src/kbMarkdown.tsx`, editor in `web/src/pages/KnowledgeEditor.tsx` (caricato solo quando si modifica), bozza locale in `regia.kb.bozza.<id>`.
- **Test:** `internal/itest/knowledge_test.go` (`TestKnowledge`), diff e testo piano in `internal/modules/knowledge/diff_test.go`.
- **Dati di esempio:** `scripts/dev-demo-knowledge.sh [url]`, richiamato da `dev-demo-data.sh`: spazio «Documentazione IT» (DOC) con il runbook del Portale B2B collegato alle applicazioni, l'ADR collegato alla richiesta B2B, la policy di sicurezza controllata e approvata (revisione di Giulia Sala, approvazione di Andrea Fontana) con la versione successiva in lavorazione, un verbale con una menzione; spazio riservato «Sicurezza operativa» (SOC) per il gruppo Sicurezza.

## Dalla bozza privata alla pagina

La migrazione 0411 introduce `kb_private_drafts`. Le operazioni su `/api/v1/kb/drafts` lavorano per organizzazione e autore. La bozza resta separata dagli elementi, dalle versioni pubblicate e dalla ricerca. L’elenco personale restituisce i metadati. Il testo si legge aprendo la singola bozza. Per gli spazi disponibili si verificano anche i diritti di scrittura.

Il salvataggio automatico mette in coda le scritture e invia la revisione attesa. Una copia locale di recupero è associata alla persona e all’organizzazione. «Annulla» permette di conservare la bozza, eliminarla con conferma o proseguire. Quando si condivide, `POST /kb/drafts/{id}/publish` scrive la pagina e consuma la bozza nella stessa transazione. Una modifica concorrente alla bozza o alla versione di partenza impedisce la sovrascrittura. Per salvare subito una pagina esistente, prima del primo autosalvataggio, resta disponibile `PUT /kb/pages/{key}`.

## Ricerca e navigazione

La ricerca in testata e Ctrl/Cmd+K aprono la stessa finestra. Invio apre il risultato selezionato. Maiusc+Invio passa a `/cerca` con filtri e paginazione. La ricerca di Documenti parte con `tipo=page`. Le query degli elementi con `documents=1` ricevono stato di controllo, versione corrente e versione approvata dei soli documenti restituiti. La ricerca usa il testo della versione corrente. La lettura apre di norma la versione in vigore per chi consulta. Chi scrive o deve decidere vede la versione in lavoro.

Preferiti e pagine recenti sono locali al browser e alla persona. Si conservano solo i codici e si recuperano i titoli con i permessi correnti. Per le pagine del piano documentale si possono consultare i cicli del progetto. L’inserimento degli esiti nell’editor salva un riepilogo datato nel testo. Gli aggiornamenti del ciclo non riscrivono una versione già salvata.

«Inserisci nota di rilascio» legge il change indicato. L’autore può scegliere tra anteprima e certificazioni esistenti. Nel secondo caso il link punta alla versione selezionata e il riepilogo include la sua impronta. La tabella distingue le versioni dichiarate da quelle pianificate. Il comando esegue soltanto una lettura delle fonti. Prima di condividere il testo si deve verificare a chi sarà visibile.

## File

La pagina e il fascicolo generano i file nel browser. `documentFile.ts` legge il contenuto preparato per l’esportazione e carica su richiesta `pdfmake` oppure `docx`. Il generatore riusa la versione scelta e la visibilità del fascicolo. Le immagini incorporate provengono dagli allegati accessibili. Se non è possibile ottenere un’immagine, l’esportazione segnala l’errore. I file allegati separatamente restano disponibili con l’opzione dedicata nell’archivio Markdown. La copia Word è modificabile e non certifica le modifiche successive al download.

Le prove di regressione sono in `internal/itest/knowledge_test.go`, `web/e2e/conoscenza/ricerca-documenti.spec.ts` e `web/e2e/progetti/piano-documentale.spec.ts`.

## Verifica con due profili

Ripeti il [tutorial Documenti](../guide/10-documenti.md) con un autore e un lettore dello spazio. Prima della condivisione verifica che la bozza sia recuperabile solo dall’autore e assente dalla ricerca. Dopo la condivisione verifica la chiave e la prima versione. Cerca una frase del testo dalla pagina Documenti e dalla ricerca globale. Controlla separatamente che un autore del portale assegnato a un solo documento di progetto non ottenga accesso allo spazio.

Per una pagina controllata prova anche `controlled_docs` nelle [regole dell’organizzazione](chi-approva.md). Con il vincolo attivo usa autore, revisore e firmatario distinti. Scarica PDF e DOCX per la stessa versione, controlla titolo e contenuto e verifica che non includano commenti o allegati separati.
