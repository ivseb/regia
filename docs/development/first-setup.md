# Primo avvio guidato

Pagina `/settings/setup` («Inizia da qui»), solo per `tenant.admin`. Una pagina sola: la domanda iniziale (`SetupStart.tsx`) finché l'organizzazione è nuova, poi un solo elenco (`SetupList.tsx`); «Che cosa ha portato» (`SetupApplied.tsx`) si apre dal primo passo. Gli indirizzi delle vecchie schede (`?tab=guide`, `steps`, `models`, `applied`) restano validi. Vedi la [procedura per chi installa e amministra](../first-setup.md).

## Inizializzazione, deleghe e prova

- Su un database senza account e senza organizzazioni, `regia serve` genera un codice casuale di 32 byte in `keys/setup.code` con permessi 0600. Il processo conserva il digest e la scadenza. La configurazione pubblica del login espone soltanto il flag `setup`. `POST /api/v1/auth/setup` consuma il codice dopo il commit. `tenant.Create` serializza il controllo di prima inizializzazione con la creazione da terminale. La prima organizzazione e il suo amministratore di istanza nascono nella stessa transazione. L’accesso passa dal login ordinario.
- `GET/POST /api/v1/setup/assignments` richiede la sessione dell’organizzazione. L’incarico dipende dalla delega, con cancellazione a cascata. La verifica della titolarità diretta o tramite gruppo avviene anche alla scrittura. L’amministratore apre, conferma, riapre e ritira. Il delegato invia per conferma. La migrazione 0442 attiva RLS su entrambe le tabelle.
- `POST /api/v1/setup/test-run` richiede l'amministratore. Controlla solo i moduli accesi. La prova della richiesta usa creazione, transizione e anteprima vere in una sottotransazione, annullata prima di scrivere il riepilogo nel registro. Se niente blocca, il passo «Prova» è fatto. Un controllo nuovo si aggiunge in `setup.PilotChecks` o in `internal/api/setup/setup_trial.go`, con il testo `setupGuide.<chiave>` e il collegamento in `SetupTrial.tsx`.
- Prove in `internal/itest/setup_guide_test.go`, `internal/itest/setup_start_test.go`, `internal/itest/setup_copy_test.go`, `web/e2e/setup/setup-onboarding.spec.ts` e `web/e2e/setup/first-setup.spec.ts`. Quest’ultima avvia un processo dedicato con una directory temporanea vuota. Codice: `internal/api/shared/initial_setup.go` (codice di accesso), `internal/api/setup/first_access.go` (primo accesso), `internal/api/setup/provisioners.go` (inizializzazione dei moduli), `web/src/pages/setup/Setup.tsx`, `web/src/pages/setup/SetupStrip.tsx`, migrazione `0061_primo_avvio.sql`.

- La tabella `setup_guide` conteneva la bozza della vecchia guida: nessuno la legge più.

## Scelta di partenza
`GET /api/v1/setup/start?choice=…&finance=…` (anteprima) e `POST /api/v1/setup/start` (`internal/api/setup/setup_start.go`). Chi configura dice come vuole lavorare; quali modelli servono e in che ordine lo decide `startModels`:

| Scelta | Modelli |
|---|---|
| `regulated` | `regulated_sdlc`, poi `demand_project` |
| `standard` | `demand_project` |
| `team` | `solo_person` (con `board_key` e `team_name`) |
| `empty` | nessuno: si ricorda solo la scelta (passo `start` in `setup_reviewed_steps`) |

`finance` aggiunge i cataloghi DORA e NIS2 ai modelli e accende il modulo che li contiene. Tutto avviene in una transazione; l'anteprima è la stessa esecuzione, annullata. Un modello che non porta DORA la spegne solo se nessuno l'ha scelta prima (`risk.DoraChosen`): applicarne un secondo non toglie una norma a cui l'organizzazione è soggetta.

Un'organizzazione nasce **senza struttura presupposta**: nessun comitato, nessun ufficio che valuta, nessuna firma di gruppi che potrebbero non esistere. Ogni modulo separa `ProvisionBase` (tipi, processi, firme dello sponsor o del responsabile) da `ProvisionStructure` (comitati, uffici, regole che li citano); la seconda parte solo con `regulated` e con i modelli che la dichiarano. `standard` resta alla base (`setupModel.Light`): chi passa dopo a `regulated` riceve la struttura, e ciò che ha già cambiato resta com'è.

L'anteprima e il risultato portano anche `story` (`internal/api/setup/setup_story.go`): il racconto per capitoli (richiesta, progetto, rilascio, incidente, rischio, oppure il solo lavoro del team) letto dalla configurazione vera nella stessa transazione. Lo disegna `web/src/pages/setup/SetupStory.tsx`; l'elenco completo delle voci sta sotto, chiuso e diviso per argomento (`topicOf` in `storyModel.ts`).

La domanda compare da sola solo in un'organizzazione nuova (`fresh`: una persona, nessun team, nessun elemento, nessuna scelta). Le altre vedono subito l'elenco.

### Copia da un'altra organizzazione
`GET /api/v1/setup/copy` elenca le organizzazioni da cui si può copiare, `GET /api/v1/setup/copy/{tenant}` mostra che cosa arriva, `POST /api/v1/setup/copy/{tenant}` copia (`internal/api/setup/setup_copy.go`; la copia vera è `sandbox.CopyOrganization`, vedi [sandbox.md](sandbox.md#copia-tra-organizzazioni)). Serve `tenant.admin` da entrambe le parti: un'organizzazione che non si amministra risponde 404. La copia **sostituisce** la configurazione di partenza, quindi è ammessa solo se `setup.IsUnused`: nessun elemento, nessun esercizio e al più una persona, inviti compresi; altrimenti `validation.setup.copy_not_empty`. L'anteprima è la stessa copia, annullata. Il registro la ricorda in tutte e due le organizzazioni (`setup.copy.apply`, `setup.copy.source`).

## Passi (elenco calcolato)
Dieci passi: `start`, `modules`, `people`, `team`, `advice`, `bodies`, `budget`, `regulations`, `code`, `trial`. Lo stato lo calcola `computeSetup` da ciò che c'è: nessuna spunta a mano. `reason` dice perché un passo resta aperto quando qualcosa c'è già: `uncovered_roles` ([Chi fa cosa](who-does-what.md)), `unstaffed` (comitati con meno di due persone), `unverified` (norme con testi da verificare). Un passo di un modulo spento non compare. `POST|DELETE /setup/steps/{key}/reviewed` mette da parte un passo («Per ora va bene così», `skipped`) o lo riprende; `start`, `people` e `trial` non si mettono da parte. Le incoerenze di `GET /setup/path` stanno sotto il passo che le riguarda (`AREA_STEP` in `setupSteps.ts`). A passi completi la pagina si può richiudere (`setup_state`).

## Modelli per tipo di azienda
`SetupCatalogItem` (`internal/api/setup/setup_models.go`) elenca i modelli. Un modello **non duplica** niente: rilancia le `Provision` dei moduli (idempotenti), importa gli starter dei cataloghi (`grc.ImportStarter`), accende i moduli e aggiunge gli organi di governo tipici. Disponibili: `bank_insurance` (DORA, NIS2, quattro comitati, tutti i moduli) e `lean_demand` («Demand snello, valutazioni nel progetto»: le stesse Provision più `reviews.ApplyLean`, che sposta le valutazioni sul progetto e sui work package con nuove versioni dei processi; l'anteprima elenca anche i tipi di valutazione e le nuove versioni, vedi [project-assessments.md](project-assessments.md)). Lo stesso modello si applica da riga di comando a un'organizzazione esistente con `regia tenant apply-model`. `software_house`, `pmi`, `pa`, `consulente` hanno la struttura ma sono «in arrivo» (`Available: false`: anteprima e applicazione rifiutate con `validation.setup.model_unavailable`).

L'**anteprima** esegue il modello in un punto di salvataggio (`tx.Begin`) e lo annulla: l'elenco è quello vero, non una descrizione scritta a parte. Ogni voce è «nuovo» o «già presente»; applicare due volte non crea doppioni.

I testi normativi dei cataloghi di partenza sono segnati **«da verificare»** (badge e nota) finché un amministratore non li conferma (`POST /setup/applied/catalogs/{key}/verify`, riga `catalogo` con `verified_at`). Vale per ogni framework con `frameworks.starter`, anche se importato a mano.

### Modello «SDLC regolato» (`regulated_sdlc`)
Parte del modello snello e aggiunge `regolato.Apply` (`internal/modules/regulated`, contenuti d'esempio generici in `starter/*.json`, nei formati che i moduli già importano). Gira dopo la creazione degli organi (le politiche li citano) e prima della traduzione dei nomi. Ogni passo è «crea se manca»: riapplicato non duplica e non tocca ciò che l'organizzazione ha già scritto (nell'anteprima è «già presente»; una politica «Chi approva» si riscrive solo se è ancora alla versione 1).
- **Campi** del progetto (dimensione, metodologia, esposizione, dati personali, AI, cloud, fornitori, funzione critica, coinvolgimento della Design Authority) e due calcolati (classe di sicurezza, giorni e budget di test e automazione); le opzioni del tipo di intervento si rinominano, non si aggiungono.
- **Etichette di criticità**, **catalogo d'esempio** dei requisiti (con `owner_from: catalog_team`, vedi N2), **sei questionari** con i loro tipi di valutazione e le regole di apertura sul processo del progetto, **modelli di piano** (cascata a sette fasi, predefinito se ancora «mixed»; correttiva) e processo variante `project_corrective`, **piano documentale** per dimensione.
- **Chi approva**: cancello di fase per dimensione (grande a due firme, con la Design Authority se coinvolta), change request del progetto, budget oltre 50.000 euro al comitato investimenti; l'autorizzazione del change per classe e l'accettazione UAT sono già quelle di partenza dei moduli.
- **Vulnerabilità e test**: tempi 30/60/90 giorni uguali per tutte le criticità, eccezioni fino a 365 giorni, gate di produzione (blocca) e di collaudo (avvisa), criteri di uscita dei cicli, cadenza dei test di sicurezza 12/24/36 mesi.
- **Deroghe, change, agenda**: tre classi di deroga, due modelli di change standard in bozza (non approvati), finestra della Design Authority nel mese successivo.
- Il parere di conformità (N5) si apre una volta sola per progetto: `open_review` con regola deduplica per tipo e bersaglio.
Non fa: DORA (`Catalogs` vuoto), campagna d'esempio, import CSV del catalogo.

## Che cosa ha portato e ripristino
`setup_applied_models` ricorda i modelli applicati, gli oggetti che hanno portato e le verifiche. I processi di partenza si riconoscono dalla chiave (registro `engine.Starter`), senza riga. Per ognuno si confronta la versione pubblicata con l'**originale**, cioè l'ultima versione creata dalla stessa transazione di provisioning (stesso `created_at`, `baseline` in `internal/api/setup/setup_applied.go`): non il file nudo, perché i moduli lo integrano alla creazione (gate delle valutazioni e dei requisiti). Se differisce è «modificato» e `Ripristina` (con anteprima della differenza e `from_version` contro le pubblicazioni concorrenti) salva l'originale come bozza e lo pubblica come nuova versione; le richieste già avviate restano sulla loro versione. Limite noto: se un modulo viene provisionato in un secondo momento, le sue integrazioni non rientrano nell'originale.

## Stati vuoti
`web/src/views/EmptyList.tsx` (liste di richieste, rischi, incidenti, controlli, documenti, applicazioni, asset, impatti: appare se non esiste nemmeno un elemento del tipo), più piccoli interventi in Board, Rischi, Conformità e Documenti. Testi in `work-empty.ts`.

## Prova
`internal/itest/setup_test.go` e `web/e2e/setup/setup-onboarding.spec.ts` (tenant `avvio` creato da `scripts/dev-seed.sh`, account `avvio@demo.test`).
