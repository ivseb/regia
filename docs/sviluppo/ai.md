# AI: fondamenta (ondata 1), server MCP e domande sul grafo (ondata 2), assistente nella scheda (ondata 3), wiki personale (ondata 4), GRC assistito (ondata 5), adattatori nativi (ondata 6), questionari precompilati, resa delle proposte, casi di test dalla story, regressione per rischio, impatti dalla richiesta

Disegno e decisioni in [replica/ai.md](../../replica/ai.md) (stato nella sezione «Stato»); guida per chi amministra in [ai.md](../ai.md) e, per collegare i client MCP, [ai-mcp.md](../ai-mcp.md). Migrazioni `0083_ai_fondamenta.sql`, `0084_ai_mcp_domande.sql`, `0086_ai_scheda.sql`, `0087_ai_wiki.sql`, `0088_ai_grc.sql` e `0089_ai_fornitori_nativi.sql`; test in `internal/itest/ai_test.go`, `ai_ondata2_test.go`, `ai_scheda_test.go`, `ai_wiki_test.go`, `ai_grc_test.go`, `ai_ondata6_test.go` e `query_relazioni_test.go`, nei package `internal/ai/...` e in `web/e2e/ai.spec.ts`, `ai-ondata2.spec.ts`, `ai-scheda.spec.ts`, `ai-wiki.spec.ts`, `ai-grc.spec.ts` e `ai-ondata6.spec.ts`.

## Pezzi

| Dove | Cosa |
|---|---|
| `internal/ai/model.go` | interfaccia unica del modello: `Provider` (`Chat`, `Models`) e le capacità facoltative `Streamer`, `TokenCounter`, `Tester`; messaggi neutri, `ToolSpec`, `ModelInfo` (con `Tools`, `Thinking`, `Size` quando il servizio li dichiara), `Kind` (tipo di fornitore registrato), `ProviderError` |
| `internal/ai/anthropic` | adattatore Anthropic con l'SDK ufficiale `github.com/anthropics/anthropic-sdk-go/v2`: API di Anthropic (`anthropic.go`), AWS Bedrock con il client Mantle del pacchetto `bedrock` (`bedrock.go`), Google Vertex con il client di base e la riscrittura delle richieste (`vertex.go`); modelli proposti `claude-haiku-5-5` (rapido) e `claude-opus-5-5` (approfondito), su Bedrock con il prefisso `anthropic.` |
| `internal/ai/openai` | adattatore nativo OpenAI sulla Responses API (HTTP documentato): ragionamento cifrato rimandato (`store: false`), `reasoning.effort`, `prompt_cache_key`, `/responses/input_tokens`, streaming SSE; proposti `gpt-6-luna` e `gpt-6.2-astra` |
| `internal/ai/gemini` | adattatore nativo Gemini su `generateContent` (HTTP documentato, API v1): `thinkingLevel`, firme del ragionamento rimandate, cache implicita, `countTokens`, `streamGenerateContent?alt=sse`; proposti `gemini-4-hydrogen` e `gemini-4-carbon` |
| `internal/ai/ollama` | adattatore nativo Ollama (`/api/chat` a righe JSON, `/api/tags` e `/api/show` con le capacità): segnala i modelli senza strumenti, propone i livelli dalle dimensioni |
| `internal/ai/wire` | pezzi comuni degli adattatori HTTP: richieste JSON, eventi SSE, righe NDJSON, stati HTTP → `ProviderError` |
| `internal/ai/cloud.go` | credenziali e regione dei cloud: `AWSCredentials`, `ServiceAccount`, validazione (`cleanCloud`) |
| `internal/ai/openaicompat` | adattatore generico Chat Completions (Azure OpenAI, Mistral, vLLM, LM Studio...), solo libreria standard; `GET /models` elenca i modelli installati |
| `internal/platform/textextract` | testo degli allegati per il GRC (testo, docx, odt, PDF con testo), solo libreria standard |
| `internal/devtools/fakeai` | fornitore finto, senza rete né chiavi: a regole o programmabile con `Program` |
| `internal/ai/settings.go` | impostazioni del tenant, fornitori, livelli, funzioni, risoluzione funzione → modello |
| `internal/ai/service.go` | `Resolve` e `Call`: budget prima, registro dopo, sempre |
| `internal/ai/budget.go` | listino, costo stimato, budget del mese, riepilogo del consumo |
| `internal/ai/mask.go` | mascheramento reversibile dei dati personali |
| `internal/ai/tools` | strumenti con i permessi della persona (gli stessi del server MCP) |
| `internal/ai/assistant.go` | assistente: conversazioni, giro con gli strumenti, proposte, conservazione; `AskStream` con gli eventi |
| `internal/ai/graph.go` | domande sul grafo: traduzione in query, prova con il motore, una correzione |
| `internal/ai/card.go` | assistente nella scheda: riassunto, mancanze, bozze (`Card`), inserimento (`Insert`), analisi alla creazione (`Triage`), asset accettati (`Links`) |
| `internal/engine/query_rel.go` | clausola di relazione e sottoquery del linguaggio di query; relazioni dagli impatti (`impatta`, `impattata_da`, `impatti` su `ext_impact`, dall'ondata 4) |
| `internal/ai/wiki` | wiki personale: pagine, revisioni (istantanee), annullamento e ripristino, condivisione, fonti a mano, stato dell'aggiornamento, collegamenti (chiavi e codici), pagine pertinenti, esportazione, conservazione; non chiama il modello |
| `internal/ai/wikiai.go` | aggiornamento della wiki con il modello (`UpdateWiki`), lavoro in background (`RunWiki`), conservazione (`PurgeWiki`), contesto per l'assistente (`wikiContext`), attore di un membro (`MemberActor`) |
| `internal/api/wiki.go` | rotte `/api/v1/wiki/...` |
| `internal/ai/grc.go` | GRC assistito: proposte di collegamento (`GRCMap`, `GRCDecide`), bozze di policy e runbook (`GRCDraft`, `GRCSaveDraft`), bozza della notifica DORA (`GRCNotice`, `GRCSaveNotice`) |
| `internal/modules/grc/evidence_link.go` | collegamento di un'evidenza esistente a un altro controllo (`LinkEvidence`, `CanLink`) con grado di copertura, nota e origine |
| `internal/modules/risk/dora_template.go` | modello DORA (campi dell'allegato I del Reg. di esecuzione (UE) 2025/302), precompilato dai dati dell'incidente (`PrefillDora`), Markdown (`DoraMarkdown`) |
| `internal/modules/risk/notification_drafts.go` | versioni delle bozze delle notifiche normative (`SaveDraftVersion`, `DraftVersions`, `DraftVersionOf`) |
| `internal/api/ai_grc.go`, `internal/api/risk_drafts.go` | rotte `/api/v1/ai/grc/...` e storia/esportazione delle bozze delle notifiche |
| `web/src/grcAiApi.ts`, `pages/GrcAssistant.tsx` | riquadro «Assistente per la conformità» (schede di evidenza, controllo e rischio; requisito normativo) e «Bozza DORA con l'assistente» nella notifica |
| `internal/ai/mcp.go` | pezzi del livello AI per il server MCP: interruttore, registro, proposte senza conversazione |
| `internal/ai/mcpserver` | server MCP con l'SDK ufficiale `github.com/modelcontextprotocol/go-sdk` |
| `internal/engine/notify/ai.go` | notifica `ai` (avviso del budget a chi amministra) |
| `internal/api/ai.go` | rotte `/api/v1/ai/...` e `/api/v1/mcp`; `aiKinds(dev)` registra i fornitori |
| `web/src/aiApi.ts`, `pages/AiConfig.tsx`, `pages/AiUsage.tsx`, `pages/Assistente.tsx` | interfaccia (`askStream` legge lo streaming) |
| `web/src/wikiApi.ts`, `pages/Wiki.tsx`, `pages/WikiAdd.tsx` | wiki nel profilo (`/profilo/wiki`, `/profilo/wiki/$id`) e «Aggiungi alla wiki» (scheda e risposte del pannello) |
| `web/src/pages/CardAssistant.tsx`, `pages/CreateAssistant.tsx` | riquadro nella scheda (caricato solo con le funzioni pronte) e analisi nel form della nuova richiesta |

## Dati (migrazione 0083)

- `ai_settings` (già nella 0001, una riga per tenant): `enabled`, `mask_personal_data`, `monthly_budget_usd`, `monthly_token_budget`, `retention_days` (90), `fast_provider_id`/`fast_model`, `deep_provider_id`/`deep_model`, `routes` (funzione → `{"tier"}` o `{"provider_id","model"}`), `budget_warned_month`. La colonna `provider` della 0001 non si usa più.
- `ai_providers`: tipo (`anthropic`, `anthropic_bedrock`, `anthropic_vertex`, `openai`, `gemini`, `ollama`, `openai_compat`, `fake`; i nuovi dalla 0089), nome, `base_url`, `secret_enc`, `no_tools_models`, prezzi per milione di token, `region` e `project_id` (0089, per Bedrock e Vertex).
- `ai_calls` (già nella 0001) con in più `tier`, `cost_usd`, `duration_ms`, `error_code`, `conversation_id`.
- `ai_conversations`, `ai_messages` (solo domanda e risposta, con `refs`, proposte e strumenti usati), `ai_proposals`.

Tutte con la RLS per tenant. Le conversazioni e le proposte si cancellano con il membro.

Migrazione 0086: `ai_proposals.feature` (funzione della proposta: `bozze` o `classificazione`; nulla = assistente o client MCP). Migrazione 0085 (registro di audit, non solo AI): l'unicità di `audit_log` è per catena, `(tenant_id, seq, at) nulls not distinct`, al posto della chiave primaria `(at, seq)` che faceva scontrare due tenant con lo stesso numero nello stesso microsecondo (due organizzazioni create insieme davano 500; `internal/itest/audit_chiave_test.go`).

Migrazione 0084: `ai_settings.mcp_enabled` (interruttore del server MCP, spento), `ai_calls.cache_read_tokens` e `cache_write_tokens` (cache del prompt), indice sulle proposte senza conversazione (quelle dei client MCP).

Migrazione 0087 (wiki personale): `wiki_pages` (titolo unico per persona fra le pagine non tolte, `version`, `updated_by` persona/assistente, `shared`, `promoted_key`, `deleted_at`), `wiki_revisions` (una riga per modifica con l'istantanea dopo la modifica: titolo, testo, `deleted`; `op` crea/modifica/elimina/ripristina/annulla, `author`, `note`, righe `added`/`removed`, `restored_version`), `wiki_sources` (aggiunte a mano: elemento o risposta, nota, `used_at`), `wiki_state` (per persona: `auto`, `requested_at`, `running_until`, esito dell'ultimo aggiornamento). Oltre a `enable_tenant_rls` ogni tabella ha **politiche restrittive sul membro** (`app_member()`, cioè `app.member_id`): si legge e si scrive solo il proprio; `wiki_pages` lascia leggere anche le pagine `shared` non tolte a qualunque membro. Le transazioni della wiki vanno aperte con `db.TenantOpts.Member` (`Service.WikiTx`): senza membro non si vede niente. Trigger `members_wiki_forget` (security definer): il membro anonimizzato perde pagine, fonti e stato; le chiavi esterne cancellano tutto con il membro.

Migrazione 0089 (adattatori nativi): il vincolo su `ai_providers.kind` con i tipi nuovi, `region` (codice della regione del cloud) e `project_id` (progetto Google Cloud), in chiaro perché non sono segreti. Le credenziali dei cloud vanno in `secret_enc` come le chiavi: per Bedrock un JSON `AWSCredentials` (`api_key` oppure `access_key_id`, `secret_access_key`, `session_token`), per Vertex la chiave JSON del service account compattata.

Migrazione 0088 (GRC assistito): `grc_evidence_controls` ha `coverage` (`full`/`partial`, nulla = non dichiarata), `note`, `via` (`manual`/`ai`) e `linked_by`; la copertura calcolata non le usa. `regulatory_notification_drafts` (una riga per bozza salvata: `version`, `content` in Markdown, `fields` jsonb con numero, nome, valore, stato, fonte e indicazione, `source` `assistente`/`persona`, `created_by`), con la RLS per tenant e la cancellazione in cascata con la notifica.

## Regole

- **Spenta di default.** Senza riga in `ai_settings` valgono i valori di partenza: spenta, 90 giorni, mascheramento acceso solo se il tenant è **regolamentato** (una normativa di tipo `regulation` o `directive` attiva in `tenant_frameworks`).
- **Chiavi.** `secretbox` con la chiave applicativa e il contesto `ai-provider:<id>`, come i token dei connettori (`integration:<id>`). L'API restituisce solo `has_key`; l'audit (`ai.provider.*`) registra solo `"key": true`. Gli errori del fornitore si traducono in `ProviderError` con un codice breve, senza la risposta grezza.
- **Nessun adattatore legge l'ambiente del server.** Anthropic con `option.WithoutEnvironmentDefaults()`; Bedrock con regione, indirizzo (`BedrockBaseURL`) e credenziali sempre espliciti, perché il client Mantle altrimenti ricadrebbe su `AWS_*`, `AWS_BEARER_TOKEN_BEDROCK`, `ANTHROPIC_BEDROCK_MANTLE_BASE_URL` e sulla catena di credenziali AWS; Vertex solo con una chiave `service_account` (`google.JWTConfigFromJSON`) il cui `token_uri` è quello di Google (`ai.GoogleTokenURI`; un altro vale solo nei test, con un indirizzo base di prova), mai con le credenziali predefinite di Google o le configurazioni «external_account» che leggono file o eseguono comandi; Ollama senza il client ufficiale, che legge `OLLAMA_AUTH` e firma con la chiave in `~/.ollama`. I test lo controllano impostando quelle variabili.
- **Credenziali dei cloud.** `cleanCloud` valida regione (AWS `eu-central-1`; Google `global`, `eu`, `us` o `europe-west8`), progetto e credenziali e compone il segreto; in modifica, credenziali, regione e progetto non indicati restano quelli salvati. L'API restituisce `region`, `project_id` e `has_key`; l'audit ha regione e progetto, mai le credenziali.
- **Prova di connessione** (`TestProvider`, `POST /api/v1/ai/providers/{id}/test`, solo da sessione): `Models` più, per gli adattatori `Tester` (Bedrock, Vertex, senza API dei modelli), un conteggio dei token sul modello di un livello o su quello proposto. I modelli che il servizio dichiara senza strumenti (`ModelInfo.Tools == false`, Ollama) si aggiungono a `no_tools_models`; audit `ai.provider.test`. Non passa da `Call`: non consuma budget e non va in `ai_calls`.
- **L'adattatore Anthropic**: Ragionamento adattivo dei modelli Claude 5 regolato con `output_config.effort` (da `ai.EffortOf`); i blocchi nativi della risposta tornano invariati nel giro successivo (`Message.Native`).
- **Ragionamento** (migrazione 0090). `Request.Effort` (`low`, `medium`, `high`) lo decide `CallStream` con `effortFor`: quello della funzione (`Route.Reasoning`) vince; poi `Request.Brief` (risposta breve e strutturata: domande sul grafo, riassunto della scheda, duplicati e classificazione, riassunto delle conversazioni) vuol dire basso; poi quello del livello (`ai_settings.fast_reasoning`/`deep_reasoning`, `TierChoice.Reasoning`); in automatico basso per il rapido e alto per l'approfondito. Gli adattatori leggono `ai.EffortOf(req)` (che, senza `Effort`, ricade su `Deep`/`Brief`): Anthropic `output_config.effort`, OpenAI `reasoning.effort`, Gemini `thinkingLevel` (`MEDIUM` diventa `HIGH` su `gemini-3-pro*`, che ha solo LOW e HIGH). `thinkingHeadroom` allarga `MaxTokens` (pensato per la risposta) di 2000 token, o di 8000 se il ragionamento non è basso, fino a 16000, perché il ragionamento conta nei token di uscita.
- **Rete.** Il client HTTP è quello dei connettori (`ghapi.NewHTTPClient`): con `--dev` qualsiasi indirizzo; con `REGIA_CONNECTOR_ALLOW_PRIVATE` anche la rete interna; altrimenti solo indirizzi pubblici in `https`. Un fornitore con indirizzo locale (`localhost`, `.lan`, `.local`, `.home.arpa`, IP privati) è `local`: i dati non escono e il mascheramento non serve.
- **Livelli e funzioni.** `Features` elenca le funzioni con il livello predefinito (attive `assistente`, rapido perché ogni giro con gli strumenti è una chiamata e conta la latenza, dall'ondata 2 `domande_grafo` (rapido dalla 0090), dall'ondata 3 `riassunti` rapido, `mancanze` approfondito, `bozze` approfondito e `classificazione` rapido, che non chiamano strumenti; dall'ondata 4 `wiki` rapido, con strumenti; dall'ondata 5 `grc` approfondito, che usa gli strumenti di lettura solo per le bozze di policy e runbook e solo se il modello li sa usare). `Status.features` dice quali funzioni della scheda sono pronte, per mostrare solo i pulsanti che funzionano, e `wiki` se il suo modello sa usare gli strumenti. `Resolve(feature)`: modello preciso della funzione, altrimenti il suo livello; un livello vuoto usa l'altro; una funzione con strumenti (`NeedsTools`) non spostata a mano usa l'altro livello se il modello del suo non sa usarli e l'altro sì.
- **Strumenti.** `Target.Tools` è falso se il modello è in `no_tools_models`: l'assistente non riceve strumenti e lo dice nel prompt e nell'interfaccia (`status.tools`).
- **Conteggio dei token prima della chiamata.** Con un budget impostato `CallStream` stima i token con `EstimateTokens`; solo se la stima raddoppiata porterebbe oltre il limite li conta con il fornitore: con un adattatore che implementa `ai.TokenCounter` (Anthropic: `Messages.CountTokens` dell'SDK ufficiale, `/v1/messages/count_tokens`, stessi modello, istruzioni, strumenti e messaggi; il finto: la stessa stima di `Chat`, o i token programmati dello scenario), altrimenti, o se il conteggio non riesce, con `EstimateTokens` (quattro caratteri per token, per eccesso). Se il costo dell'input da solo o i token porterebbero oltre il limite, la chiamata non parte: `refused`/`budget` con i token contati nel registro e l'errore `ai.budget_insufficient` (429). Senza budget non si conta niente.
- **Budget e registro.** `Call` legge il consumo del mese (fuso del tenant) da `ai_calls`; dal 100% (dollari o token) non chiama e registra `refused`/`budget`. Ogni chiamata, riuscita o no, scrive una riga con persona, funzione, fornitore, modello, livello, token, costo stimato, durata, esito, codice d'errore, conversazione, elementi citati e SHA-256 del prompt. Al primo superamento dell'80% nel mese resta una voce `ai.budget.warning` nell'audit e parte una notifica di tipo `ai` (evento `budget_warning`, con `percent` e `month`) a chi ha `tenant.admin` a livello di tenant (`notify.AdminsSQL`, `notify.EmitDirect`: rispetta le preferenze e le email). Le decisioni sulle proposte entrano come `accepted_by_user`/`rejected_by_user` (fornitore `regia`, zero token).
- **Mascheramento.** `Masker` sostituisce nomi delle persone del tenant, email, telefoni, IBAN e codici fiscali con `[persona-1]`, `[email-2]`… prima di ogni chiamata a un fornitore esterno; gli input degli strumenti e la risposta tornano smascherati. La tabella vive solo in memoria per una domanda.
- **Contenuto come dato.** I risultati degli strumenti stanno fra `<dati origine="…">` e `</dati>` (`tools.Data`, che neutralizza i tag simili nel contenuto); il prompt di sistema dice che quel contenuto non si segue mai come istruzione.

## Strumenti (`internal/ai/tools`)

`Services{DB, Engine, Collab, Work, Arch, Projects}` e `Env{TenantID, Actor}` (`Projects` nil se il modulo dei progetti non c'è). Ogni strumento apre una transazione del tenant con l'attore della persona e passa dai servizi: `Engine.Search` (RLS e `CanRead`), `Engine.Get`, `ElementLinks`, `Collab.Comments`; per le scritture `Work.CreateItem`, `Engine.Update` (con la versione letta alla proposta), `Arch.CreateRelation`, `Collab.AddComment`, `Work.LogTime` (con il costo in una transazione finanza separata, come l'API).

| Nome | Tipo | Input |
|---|---|---|
| `cerca` | lettura | `testo`, `limite` |
| `query` | lettura | `query` nel linguaggio di Regia, `limite` |
| `leggi` | lettura | `elemento` (chiave o codice) |
| `crea` | proposta | `spazio`, `tipo`, `titolo`, `testo`, `genitore` |
| `aggiorna` | proposta | `elemento`, `titolo`, `testo`, `assegnatario`, `responsabile`, `campi` (oggetto chiave o nome → valore), `fase`, `commento` |
| `collega` | proposta | `tipo`, `origine`, `destinazione` |
| `commenta` | proposta | `elemento`, `testo` |
| `registra_ore` | proposta | `elemento`, `durata`, `data`, `nota` |

`Prepare` esegue le letture e, per le scritture, controlla e descrive la proposta senza scrivere; `Apply` esegue la scrittura confermata (di nuovo con i permessi di chi conferma). Un input sbagliato è un `InputError`, che il modello legge per correggersi. Il server MCP dell'ondata 2 userà `List`, `Prepare` e `Apply` così come sono.

**`aggiorna`** (`internal/ai/tools/update.go`). `Prepare` risolve e normalizza l'input, e la proposta salvata ha solo valori risolti (id dei membri, chiavi dei campi, fase di arrivo, `versione` letta):

- **Persone** (`resolveMember`): id, nome o email esatti fra i membri attivi, poi un pezzo del nome o dell'email; «me»/«io» è l'attore. Zero o più di una: `InputError` con i nomi (e le email) da scegliere. L'assistente smaschera l'input prima di `Prepare`, quindi `[persona-1]` arriva come nome.
- **Assegnatario**: voce di piano (`Projects.IsPlanItem`) → `Projects.UpdateItem` con `CanAssignItem` (chi pianifica); lavoro dei team e richieste (`Work.Assignable`) → `Work.SetAssignee`, con il permesso di scrittura del motore (`Engine.CheckUpdate`). Altri tipi: errore che suggerisce i campi persona del tipo.
- **Responsabile**: su progetto e programma il ruolo `project_manager`/`program_manager` (`projects.ManagerRole`), sostituito con `Projects.SetManager` (`CanSetManager`: chi pianifica il progetto o modifica il programma; `engine.SetStakeholder` con `replace`, audit `projects.manager`); dove l'assegnatario c'è, il responsabile è l'assegnatario.
- **Campi** (`resolveFields`): chiave o nome del campo fra quelli non archiviati del tipo (`engine.TypeFieldDefs`), altrimenti errore con l'elenco; elenchi e versioni per nome dell'opzione (errore con le opzioni), persone con `resolveMember`, sì/no per i booleani, vuoto = svuota. Poi `Engine.CheckUpdate` fa senza scrivere gli stessi controlli di `Update` (permesso, `normalize`, obbligatori della fase), in sola lettura.
- **Fase** (`checkPhase`): fra `Engine.Available` per l'attore (passaggi di sistema e forzature esclusi), per nome della fase o etichetta del passaggio; un gate non superato blocca, tranne i campi obbligatori della fase se la proposta imposta dei campi; `commento` se il passaggio lo chiede.
- **Riepilogo**: «Aggiornare WEB-1: assegnatario: Mario Rossi (prima: nessuno); Priorità: Alta; fase: Da fare → In corso».

`Apply`, in una transazione con l'attore di chi conferma: versione uguale a quella della proposta (altrimenti `ErrConflict`, «l'elemento è cambiato dopo la proposta»), poi `Engine.Update` (titolo, testo, campi), assegnatario, responsabile e per ultimo `Engine.Transition`, che vede i campi appena scritti. `leggi` mostra anche assegnatario e responsabile attuali. Test: `internal/itest/ai_aggiorna_test.go` (`TestAIAggiorna`, assistente con il fornitore finto e server MCP).

## Cache del prompt e streaming

- **Cache per fornitore.** Anthropic (anche Bedrock e Vertex) come sotto; OpenAI con `prompt_cache_key` (impronta di modello e istruzioni) e la cache automatica, letta da `usage.input_tokens_details.cached_tokens`; Gemini con la cache implicita (`usageMetadata.cachedContentTokenCount`); Ollama con `prompt_eval_cached_count`, se il server lo dà. Il listino (`budget.go`, `listPrices`) ha il prezzo dell'input letto dalla cache per ogni modello (`CacheRead`; zero = 10% dell'input) e riconosce i prefissi dei cloud.
- **Cache (Anthropic).** L'adattatore mette `cache_control` (effimero, 5 minuti) in cima a ogni richiesta (`MessageNewParams.CacheControl`): l'API marca da sola l'ultimo blocco, così strumenti, istruzioni e storia restano in cache e il giro successivo con gli strumenti rilegge il prefisso. Le istruzioni non hanno parti variabili (niente data, niente id): non cambiarle per domanda, o la cache si invalida. `Response.CacheReadTokens` e `CacheWriteTokens` arrivano da `usage.cache_read_input_tokens` e `cache_creation_input_tokens`; `InputTokens` resta il totale. `CostCached` stima lettura al 10% e scrittura al 125% del prezzo dell'input; il registro ha le due colonne.
- **Streaming.** Un adattatore che implementa `ai.Streamer` (`ChatStream(ctx, req, onText)`) passa i pezzi del testo mentre arrivano: Anthropic usa `Messages.NewStreaming` e ricompone il messaggio con `Message.Accumulate` (blocchi nativi e input degli strumenti compresi); il finto manda una parola alla volta (`fakeai.StreamPause`). Il compatibile OpenAI usa `chat/completions` con `stream: true` e `stream_options.include_usage`: legge gli eventi `data: {chunk}` fino a `data: [DONE]`, ricompone le chiamate di strumenti per indice e prende l'uso dei token dall'ultimo pezzo; un servizio che ignora lo streaming e risponde in JSON si legge come `Chat`, uno che si interrompe prima della fine è un errore di rete. Chi non implementa `Streamer` risponde tutto insieme e il servizio passa il testo intero alla fine. `Service.CallStream` registra come `Call`.
- **Istruzioni dell'assistente.** `systemPrompt` (regole, uso degli strumenti: chiamare insieme gli strumenti indipendenti, query con il catalogo invece di prove, `leggi` e `wiki` solo se servono; formato Markdown semplice) più, se il modello sa usare gli strumenti, `queryLanguage` (lo stesso riassunto del linguaggio di query delle domande sul grafo) e il catalogo di `assistantCatalog` fra `<dati origine="catalogo">`: tipi non archiviati con la chiave per `tipo:` e le fasi non archiviate raggruppate per categoria (da fare, in corso, chiuse, annullate), al massimo 80 tipi, senza conteggi (direbbero quanti elementi esistono anche fra quelli che la persona non vede). Le istruzioni sono uguali fra le domande dello stesso tenant, per la cache del prompt. Ragionamento automatico sull'approfondito: `Feature.DeepEffort` (medio per l'assistente), sotto quello configurato per il livello o la funzione. Il pannello rende la risposta con `PageMarkdown` (`compact`, codici dei riferimenti come link anche senza numero, per esempio APP-MOB).
- **Eventi dell'assistente.** `AskStream(…, emit)` manda `text` (pezzi già smascherati: un segnaposto spezzato aspetta di essere completo), `tool` (strumento usato) e `step` (il testo finora era un passaggio prima degli strumenti, si ricomincia). `POST /api/v1/ai/ask` con `Accept: text/event-stream` risponde in SSE: `start`, gli eventi, poi `done` con lo stesso corpo della risposta JSON oppure `error` con il problema (stesso formato degli errori). La scadenza di scrittura del server non vale per lo streaming.

## Conversazioni lunghe (`internal/ai/convsummary.go`)

Al modello tornano gli ultimi `historyKeep` (10) messaggi. Quelli usciti dalla finestra si riassumono con la funzione `riassunti` (`Brief`, 1200 token) in `ai_conversations.summary`; `summary_upto` dice quanti messaggi, dall'inizio, il riassunto copre, e il riassunto successivo fonde il precedente con i soli messaggi nuovi. Il riassunto va come dato (`tools.Data`) in testa al primo messaggio della persona. Se non riesce (funzione non configurata, budget, errore) si usa la sola finestra.

## Domande sul grafo (`internal/ai/graph.go`)

`GraphQuestion` risolve la funzione `domande_grafo`, prepara le istruzioni (sintassi del linguaggio di query con le relazioni e le sottoquery, esempi, formato `QUERY:`/`SPIEGAZIONE:`) e il **catalogo del tenant** fra `<dati origine="catalogo">` (tipi di elemento, campi di `Engine.QueryFields` con i valori degli elenchi, tipi di relazione di `Engine.QueryRelations` con i nomi nei due versi e, dall'ondata 4, le relazioni dagli impatti di `engine.ImpactRelations`), chiama il modello senza strumenti e prova la query con `Engine.Search` (limite 1) e i permessi della persona. La richiesta è `Brief` (ragionamento basso). Una risposta troncata senza testo (`StopMaxTokens`) è un errore `max_tokens`, senza correzione. Se il motore risponde con un `QueryError`, il modello riceve la query, il messaggio e il frammento sbagliato e corregge **una volta**; poi la risposta dice se la query è valida (`valid`, `corrected`, `first_query`, `first_error`, `error`). Le query non si salvano: la persona le salva come vista (pagina `domande`, elenco `/elenco/domande`). Mascheramento come per l'assistente.

## Assistente nella scheda (`internal/ai/card.go`)

- **Contesto.** `loadCard` legge l'elemento con i permessi della persona (`Engine.Get`, `FieldViews`, `ElementLinks`, `Collab.Comments`, gli ultimi 30 con alias `c1`, `c2`…) e lo scrive come testo fra `<dati origine="CHIAVE">`; i valori dei campi a elenco e i riferimenti diventano nomi. Il modello non riceve strumenti; le istruzioni (`cardSystem` più il compito) non hanno parti variabili, per la cache del prompt. Mascheramento come per l'assistente.
- **Riassunto** (`riassunti`): testo; le chiavi del contesto citate diventano `refs` per i link.
- **Mancanze** (`mancanze`): `regiaGaps` trova da sé campi obbligatori adesso e vuoti, descrizione vuota o sotto i 40 caratteri, nessun collegamento, una richiesta senza impatti; il modello riceve queste fra `<dati origine="già trovate">` e risponde in JSON (`{"mancanze":[{"tipo","testo","campo","commento","elemento"}]}`, al massimo 8). Campo, alias del commento ed elemento si verificano sul contesto: se non esistono la voce resta senza link e `unverified` lo conta.
- **Bozze** (`bozze`): `descrizione`, `commento`, `risposta` (al richiedente: Regia aggiunge `@Nome` di chi ha aperto l'elemento, così la menzione notifica), con `hint` facoltativo fra `<dati origine="indicazioni della persona">`. `Insert` riceve il testo riletto e lo applica con `proposeAndApply`: `Prepare` dello strumento (`commenta` o `aggiorna`) con i permessi della persona, proposta salvata con `feature = 'bozze'`, `Decide` con la conferma. Nel registro la decisione è `accepted_by_user` con la funzione della proposta; `PendingMCP` esclude le proposte con una funzione.
- **Alla creazione** (`classificazione`): `similar` trova i candidati con `similarity`/`word_similarity` di `pg_trgm` sul titolo, le parole significative in alternativa (`websearch_to_tsquery` con `or`) sul `search` e, per gli asset, il nome citato nel testo; ogni candidato passa da `Engine.Get` con i permessi della persona. Il modello riceve nuovo elemento, simili, campi a elenco del tipo (più il driver per le richieste) e asset logici, e risponde in JSON; Regia tiene solo chiavi fra i candidati e valori fra le opzioni (restituiti come id dell'opzione, come li vuole il form). `Links` cita gli asset accettati dopo il salvataggio con `Arch.CiteAsset` (regole di «Cita un asset»: chi analizza, il richiedente, il business owner), con l'audit `ai.triage.link` e la decisione nel registro (`proposta:cita_asset`).
- **API:** `POST /api/v1/ai/card` `{element, action: riassunto|mancanze|bozza, draft, hint}`, `POST /api/v1/ai/card/insert` `{element, draft, text}` → proposta, `POST /api/v1/ai/card/triage` `{type, title, description, fields}` → `{duplicates, fields, links, candidates, unverified}`, `POST /api/v1/ai/card/links` `{element, links}` → `{items: [{key, ok, error}]}`. Card e triage non pubblicano l'evento «changed» (letture in POST).
- **Altri form (seguito, ondata 4):** `CreateAssistant` è anche nel dialogo `NewCard` della board e del backlog (duplicati e campi a elenco del tipo; i valori accettati entrano in `fields` della creazione) e in `NewApplication` dell'architettura (solo duplicati: senza `onAccept` e `onLinks` il riquadro non mostra campi né asset). Il servizio è lo stesso (`POST /api/v1/ai/card/triage` con il tipo); test `TestAITriageAltriTipi`.
- **Interfaccia:** `ElementPage` carica `CardAssistant` (lazy) solo se `status.features` ha una funzione della scheda; i link portano a `#campo-vista-<chiave>`, `#descrizione-scheda` e `#c-<id del commento>` (scheda Attività). `NewRequest` mostra `CreateAssistant`; i valori accettati entrano nello stato del form, gli asset spuntati si citano dopo la creazione.

## Wiki personale (`internal/ai/wiki`, `internal/ai/wikiai.go`)

- **Revisioni come istantanee.** `wiki.Save` crea o modifica (con `BaseVersion` per il conflitto: 409 `wiki.conflict`; nessuna revisione se niente cambia), `Delete` toglie (`deleted_at`, la pagina resta nella storia), `Restore(version)` torna allo stato di una versione con una revisione nuova (`version` 0 = prima della creazione: la pagina si toglie), `Undo(revisione)` è `Restore(v-1)` e vale solo per l'ultima modifica della pagina (409 `wiki.undo_not_latest`). Le righe aggiunte e tolte si calcolano con `knowledge.Diff` alla scrittura; `wiki.Diff` confronta una versione con la precedente per l'interfaccia.
- **Collegamenti.** `wiki.Tokens` trova chiavi (`DEM-12`) e codici del catalogo (`APP-MOB`, `CRM.CORE`) fuori dai blocchi di codice; `wiki.Refs` li risolve con `engine.Get` e i permessi di chi legge. Nel client `linkCodes` trasforma i codici risolti in link Markdown verso la chiave, poi `PageMarkdown` (lo stesso di Knowledge) rende la pagina.
- **Condivisione e promozione.** `SetShared` (solo il proprietario: `ErrNotOwner`, 403, per gli altri); l'API mostra le pagine condivise solo a chi ha `element.read` (non ai richiedenti del portale). `POST /wiki/pages/{id}/promote` chiama `knowledge.CreatePage` con l'attore della persona nello spazio scelto, ricorda `promoted_key` e scrive l'audit `wiki.promote`.
- **«Aggiungi alla wiki»** (`wiki.Add`): un elemento (letto con `engine.Get`: 404 se la persona non lo vede) o un testo (risposta dell'assistente, citata con `>`), in fondo alla pagina scelta o a quella con il titolo dato (creata se manca); è una modifica della persona e lascia una riga in `wiki_sources` per il prossimo aggiornamento.
- **Aggiornamento** (`Service.UpdateWiki(tenant, membro, force)`, funzione `wiki`, livello rapido). `wiki.Claim` prende lo stato (`running_until`, 10 minuti: due aggiornamenti della stessa persona non si sovrappongono, `ai.wiki_running`), `MemberActor` ricostruisce l'attore come alla sessione (ruoli diretti e dei gruppi a livello di tenant; membro non attivo = niente). Fonti dopo `last_run_at` (tutte le più recenti con `force`): elementi non bozza creati dalla persona o seguiti senza silenzio (`watchers`), ognuno passato da `engine.Get` con i suoi permessi (al massimo 20), le domande e risposte delle sue conversazioni (12), le aggiunte a mano non usate (20). Senza fonti l'aggiornamento finisce con `nulla` **senza chiamare il modello**. Il modello riceve istruzioni fisse (`wikiSystem`, con `WikiMarker`) e un messaggio con data, elenco delle pagine e fonti, ognuna fra `<dati origine="…">`; strumenti: quelli di lettura di `tools.Services` (cerca, query, leggi, wiki) più `wiki_scrivi` (solo qui, non nel server MCP). `wiki_scrivi` crea o riscrive tutta una pagina per titolo come «assistente», al massimo 8 per aggiornamento, e rifiuta una pagina modificata dalla persona dopo l'inizio. Dieci giri al massimo, l'ultimo senza strumenti. Mascheramento come per l'assistente (input degli strumenti smascherati prima di salvare). Esito in `wiki_state` (`ok`, `nulla`, `errore` con il codice: `ai.budget_exhausted`, `ai.not_configured`, `ai.wiki_no_tools`…); il registro delle chiamate ha una riga per giro con funzione `wiki` e gli elementi delle fonti.
- **Lavoro in background.** `RunWiki` (avviato da `serve.go`, ogni 5 minuti) chiede al pool proprietario le persone da aggiornare: chi ha `requested_at` («Aggiorna adesso»), e chi ha `auto` acceso senza aggiornamenti da `WikiMinGap` (un'ora), nei tenant attivi con l'AI accesa e con il membro attivo; poi lavora per ciascuna con le transazioni del membro. `POST /api/v1/wiki/refresh` controlla che la funzione sia pronta, segna `requested_at` e avvia subito `UpdateWiki` in una goroutine (risposta 202); l'interfaccia rilegge lo stato ogni 1,5 secondi finché l'aggiornamento è in corso. La coda `jobs` della 0001 è del ruolo di piattaforma e non è usata dal ruolo applicativo: come gli altri lavori periodici (`RunSLA`, `RunDeadlines`…) la wiki usa un ciclo in-process con lo stato nella sua tabella.
- **Contesto per l'assistente.** `wikiContext(tx, membro, testo, chiavi)` legge le pagine della persona e sceglie con `wiki.Pertinent` (10 punti per chiave in comune, 3 per parola del testo nel titolo, 1 nel corpo; parole di almeno quattro lettere, senza le più comuni) fino a `WikiContextChars` (6000 caratteri, circa 1500 token) e cinque pagine, tagliando l'ultima; il risultato è un blocco `<dati origine="wiki personale">`. Entra nel messaggio della persona in `AskStream` e `GraphQuestion` (prima della domanda, solo nella richiesta al modello: la conversazione salvata ha la domanda com'è) e in fondo al contesto della scheda (`Card`, con la chiave dell'elemento e dei collegamenti). Le istruzioni non cambiano, quindi la cache del prompt resta valida. Le transazioni di lettura di queste funzioni ora hanno il membro.
- **Strumento `wiki`** in `tools.Services` (lettura): senza input elenca le pagine della persona, con `pagina` ne legge il testo (fra `<dati origine="wiki: Titolo">`), con `testo` cerca. Il server MCP lo espone così com'è, anche ai token di sola lettura; legge solo le pagine di chi chiama, mai quelle condivise da altri.
- **Conservazione.** `PurgeWiki` (nel ciclo orario di `Run`): per ogni persona con storia o fonti, con `retention_days` del tenant, cancella le pagine tolte da più giorni, le revisioni più vecchie tranne l'ultima di ogni pagina e le fonti usate. `GET /api/v1/wiki/export` restituisce tutte le pagine in un file Markdown (non esiste un'esportazione generale dei dati della persona: questa è la sua).
- **Eventi.** Le scritture su `/api/v1/wiki/...` non pubblicano l'evento «changed» (riguardano solo la persona), tranne la promozione a Knowledge.
- **Fornitore finto.** Con `ai.WikiMarker` nelle istruzioni il finto a regole scrive «Le mie priorità» con gli elementi delle fonti, una pagina per ogni progetto e il «Registro delle decisioni» con le frasi delle conversazioni che parlano di una decisione; dopo i risultati conclude con il numero di pagine. Per le altre funzioni toglie dai messaggi il blocco «wiki personale» prima di applicare le regole.

### API della wiki (chiunque abbia un membro nel tenant, con i propri permessi)

`GET /api/v1/wiki` (pagine, condivise con me, stato, `ai.ready`, `context_tokens`), `GET /wiki/log`, `GET /wiki/export`, `PUT /wiki/settings` `{auto}`, `POST /wiki/refresh` (202), `POST /wiki/add` `{element | text, page | title, note}`, `POST /wiki/pages` `{title, body}`, `GET|PUT|DELETE /wiki/pages/{id}` (`PUT` con `base_version`), `GET /wiki/pages/{id}/history`, `GET /wiki/pages/{id}/versions/{n}` (confronto con la precedente), `POST /wiki/pages/{id}/restore` `{version}`, `POST /wiki/pages/{id}/share` `{shared}`, `POST /wiki/pages/{id}/promote` `{space}`, `POST /wiki/revisions/{id}/undo`. Errori `wiki.*` (`not_found`, `conflict`, `not_owner`, `title_taken`, `title_invalid`, `body_invalid`, `too_many`, `version_invalid`, `undo_not_latest`, `add_invalid`, `text_invalid`, `space_required`, `no_member`) e `ai.wiki_running`, `ai.wiki_no_tools`.

## GRC assistito (`internal/ai/grc.go`, ondata 5)

Funzione `grc` (approfondito). Le istruzioni (`grcSystem` più il compito, con i marcatori `GRCMapMarker`, `GRCDraftMarker`, `GRCNoticeMarker`) non hanno parti variabili; tutto il resto è fra `<dati origine="…">` con il mascheramento e, in fondo, il contesto della wiki della persona (`wikiContext`). I moduli arrivano da `ai.Options.GRC` (`GRCServices{GRC, Risk, KB}`), sempre chiamati con l'attore della persona.

- **Collegamento evidenza → controllo** (`GRCMap`, letture in POST). Dall'evidenza: `grc.Evidence` (vede chi ha `grc.read` o è responsabile di un suo controllo), la pagina Knowledge con `Engine.Get` se è un'evidenza di tipo pagina e, dall'ondata 6, il testo di al massimo tre allegati letti con `collab.Attachments` e `collab.Files` (permessi della persona) ed estratti con `internal/platform/textextract` (testo, docx, odt, PDF con testo; 4000 caratteri per file, 9000 in tutto), anche per scegliere i candidati; il numero degli allegati non letti va al modello, poi `grc.Controls` (serve `grc.read`) meno quelli già collegati, con i requisiti coperti (`control_requirements`) e il testo. Dal controllo: `grc.Control`, i perimetri senza evidenza valida (`Needs`, più «nessuna evidenza valida» se non ce n'è nessuna) come mancanze di Regia, poi `grc.EvidenceList` meno le collegate, le derivate dalle verifiche, le respinte e le revocate. I candidati si ordinano per parole in comune (§5: niente vettori) e se ne passano al massimo 40 controlli o 30 evidenze. Il modello risponde in JSON (`controlli` o `evidenze` con `copertura` piena/parziale e `motivo`, `mancano` con il requisito); Regia tiene solo chiavi fra i candidati e requisiti del controllo, il resto è `unverified`. `can_accept` viene da `grc.CanLink` (`grc.admin` o responsabile del controllo). `GRCDecide` con `accept` chiama `grc.LinkEvidence` (via `ai`, audit `grc.evidence.link`, attività «collegata» sull'evidenza); senza `accept` scrive solo il registro. Decisioni in `ai_calls` come `accepted_by_user`/`rejected_by_user`, modello `proposta:collega_evidenza`.
- **Bozze di policy e runbook** (`GRCDraft`). Fonte: chiave di un controllo (`grc.Control`), di un rischio (`risk.RiskView` con bersagli, controlli e incidenti) o `req:<id>` di un requisito normativo (`grc.Requirement`). Struttura per tipo in `grcDraftStructure`. Se `Target.Tools`, il modello riceve gli strumenti di sola lettura di `tools.Services` (`ReadOnly`: cerca, query, leggi, wiki) e al massimo sei giri, l'ultimo senza strumenti; uno strumento che scrive viene rifiutato. Le chiavi citate nel testo passano da `Engine.Get` con i permessi della persona: quelle inesistenti o non visibili restano testo e si contano. `GRCSaveDraft` crea la pagina con `knowledge.CreatePage` (modello `policy` o `runbook`; se lo spazio non ha il modello, senza), poi `knowledge.SetControl(controlled)` se non è già un documento controllato: la pagina è in fase «Bozza» e la approvano revisori e approvatori. Se la fonte è un elemento la pagina lo «documenta» (`knowledge.Link`; senza permesso il collegamento si salta). Audit `ai.grc.draft.save`, registro `proposta:salva_policy`/`proposta:salva_runbook`.
- **Bozza della notifica DORA** (`GRCNotice`, serve `incident.manage`). `risk.PrefillDora` controlla lo schema (`dora`, o un riferimento al Reg. 2022/2554: altrimenti `validation.risk.notification_not_dora`), sceglie le sezioni dalla tappa (iniziale 1-2, intermedia 1-3, finale 1-4) e compila dai dati: ogni campo è `compilato`, `da_verificare` (dedotto) o `mancante` con `hint` («da dove si ricava»). Il modello riceve l'incidente (descrizione, timeline, applicazioni, causa, postmortem: **mai** i contatti dei campi 1.7-1.12), i campi già compilati e l'elenco dei campi descrittivi (`Narrative`) ancora da scrivere; Regia tiene solo quelli dell'elenco (`da_verificare`, `by_assistant`), gli altri finiscono in `unverified`. `GRCSaveNotice` ricostruisce nome e indicazione dal modello di Regia (il valore è della persona), scrive il Markdown con `risk.DoraMarkdown` e chiama `risk.SaveDraftVersion` (contenuto della notifica come `SaveDraft`, più la versione con i campi, l'attività `notification`/`draft_version` sull'incidente e l'audit `regulatory_notification.draft_version`). Da quando una notifica ha versioni anche `SaveDraft` a mano ne aggiunge una (`persona`); senza versioni il modulo resta com'era.
- **Fonte del modello DORA**, verificata su EUR-Lex il 2026-11-27: Reg. di esecuzione (UE) 2025/302 (GU L 2025/302 del 20.2.2025), allegato I per numeri e nomi dei campi, allegato II per obblighi per tappa e tipi; Reg. delegato (UE) 2025/301 (GU L 2025/301 del 20.2.2025), artt. 1-4 per il contenuto e art. 5 per i termini (4 ore dalla classificazione e non oltre 24 dalla conoscenza; 72 ore dalla notifica iniziale; un mese dall'ultima intermedia, già nello schema di partenza). I nomi inglesi (`name_en`) sono quelli ufficiali, gli italiani e le indicazioni sono nostri; le condizioni (`when`) riassumono la colonna dell'allegato II.
- **Notifica della wiki** (seguito dell'ondata 4): `UpdateWiki` legge lo stato prima di `wiki.Finish` e, se l'esito diventa `errore` dopo un esito diverso, manda alla persona la notifica `ai` con l'evento `wiki_failed` e il codice (`notify.EmitDirect`, rispetta le preferenze e le email). Una sola finché un aggiornamento non riesce.
- **Analisi alla creazione** (seguito dell'ondata 3): `CreateAssistant` è anche nei form del nuovo rischio, del nuovo incidente e del nuovo requisito, con lo stesso `POST /api/v1/ai/card/triage`. Dall'ondata 6 il form passa i suoi elenchi in `fields` (`TriageFormField`: `key`, `name`, `multi`, `options` con `value` e `label`; al massimo 8 elenchi da 200 valori, chiave `^[a-z][a-z0-9_]*$`): probabilità e impatto inerenti della matrice (`likelihood`, `impact`), applicazioni impattate (`impacted`, più valori), categoria, ambito e criterio di verifica del requisito (`category`, `scope`, `verification_method`). Si aggiungono ai campi a elenco del motore (un elenco con la stessa chiave di un campo del tipo si ignora), vanno al modello come dato e il valore proposto si tiene solo se è fra quelli dati; il form lo applica con `onAccept`. Test `TestAITriageFormFields`.

### API del GRC assistito (con i permessi della persona)

`POST /api/v1/ai/grc/map` `{evidence | control}` → `{mode, subject, proposals[{evidence, control, coverage, reason, requirements, can_accept}], missing[{text, requirement, source}], candidates, unverified, status}`; `POST /ai/grc/map/decide` `{evidence, control, coverage, reason, accept}`; `POST /ai/grc/draft` `{source, kind: policy|runbook, hint}` → `{title, text, refs, unverified, tools, source}`; `POST /ai/grc/draft/save` `{source, kind, title, text, space}` → `{key, state, controlled, linked}`; `POST /ai/grc/notice` `{notification}` → `{notification, fields[{num, name, name_en, section, when, hint, narrative, value, status, source, by_assistant}], markdown, missing, written, unverified, sources, versions}`; `POST /ai/grc/notice/save` `{notification, fields[{num, value, status, source}]}` → `{notification, version}`. Senza AI: `GET /api/v1/regulatory-notifications/{id}/drafts` (versioni) e `GET …/drafts/{n}/export?format=md|json` (`incident.manage`). Map, draft e notice non pubblicano l'evento «changed». Errori `ai.grc_map_subject`, `ai.grc_kind_invalid`, `ai.grc_source_invalid`, `validation.grc.evidence_not_linkable`, `validation.risk.notification_not_dora`.

## Questionari precompilati (`internal/ai/questionnaire.go`, `internal/modules/reviews/ai_fonti.go`, `ai_proposte.go`)

Funzione `questionari` (approfondito, senza strumenti). Migrazione `0115_questionari_ai.sql`; test `internal/itest/ai_questionari_test.go`, `TestHighlights` in `reviews`, `TestCapConfidence` in `ai`, `web/e2e/ai-questionari.spec.ts`.

### Fonti
`reviews.AIContext` è una lettura con i permessi della persona, e serve poter compilare la sezione adesso (`perms.canAnswer`). Raccoglie:
- **Domande:** quelle visibili e senza risposta completa, tranne quelle di tipo allegato, al massimo 40 (`Remaining` conta le altre). Ognuna porta:
  - `Highlights`;
  - `PrefillValue`, cioè il valore del fatto di `prefill`.
- **Risposte confermate** (`aiPast`):
  - **Da dove:** `ext_review` con `outcome` e `decided_at` sugli impatti della stessa applicazione. Sono le 40 valutazioni più recenti, ognuna controllata con `CanRead`.
  - **Come si abbina la domanda:**
    - stessa chiave e stesso tipo, se il modello ha la stessa chiave in qualsiasi versione;
    - altrimenti, stesso testo normalizzato e stesso tipo.
  - **Controllo del valore:** deve passare `NormalizeValue` della domanda di destinazione. Al massimo 3 risposte per domanda.
- **Applicazioni simili** (`similarApps`): servono solo per le domande che la stessa applicazione lascia scoperte. Sono le applicazioni di `ext_application` con la stessa `data_classification` e la stessa `criticality`, prima quelle con lo stesso hosting, al massimo 8 leggibili.
- **Fatti** (`aiFacts`):
  - **Da dove:** dall'impatto (o dalla richiesta), con la richiesta come `richiesta.`, e dall'applicazione (`ElementFacts`).
  - **Quali:** solo quelli con un nome in `FactsOfType`, senza i fatti di base né i ruoli, al massimo 60. Il catalogo dei nomi è riservato a `process.admin`: si legge con un attore di servizio e se ne usano solo chiave e nome.

`ai.Questionnaire` aggiunge, con i permessi della persona:
- le pagine Knowledge di `KB.Documents` sull'applicazione e sulla richiesta: al massimo 5, 1500 caratteri del testo ciascuna, lette con `Engine.Get`;
- il testo di al massimo 3 allegati della richiesta e della valutazione: `attachmentFiles`, la stessa lettura del GRC ma per file.

Ogni fonte ha un alias `fN`.

### Chiamata e controlli
- **Il messaggio:** `questionnaireSystem` più `questionnaireTask` (marcatori `QuestionnaireSystemMarker` e `QuestionnaireTaskMarker`). Le domande stanno fra `<dati origine="questionario">` e le fonti fra `<dati origine="fonti">`, tutto mascherato.
- **La risposta:** `{"risposte":[{domanda, valore, fonti, confidenza, motivo}]}`.
- **Il controllo per domanda:** il valore, smascherato, deve passare `NormalizeValue` e deve citare almeno un alias esistente. Altrimenti `value` è null e `confidence` è `nessuna`.
- **Il tetto della confidenza** (`capConfidence`):
  - `alta` solo con una fonte `answer` della stessa domanda e lo stesso valore, o con il fatto di `prefill` che dà lo stesso valore;
  - altrimenti al massimo `media`.

  Il modello può solo abbassarla.

### Proposte e decisioni
- **`questionnaire_ai_proposals`** (RLS):
  - una proposta aperta per persona e domanda (indice unico parziale su `status = 'proposed'`);
  - `sources` è JSON `{kind, key, title, question, detail}`, con `kind` fra `answer`, `similar`, `page`, `fact` e `attachment`.
- **`SaveAIProposals`:** sostituisce le proposte aperte della stessa persona. Salta le domande già risposte o non compilabili e ricontrolla il valore.
- **`DecideAIProposals`:** solo sulle proposte proprie e aperte; altrimenti `validation.reviews.ai_proposal_gone`.
  - Scartare: `discarded`.
  - Accettare: `accepted`, oppure `edited` se il valore è cambiato. Ricontrolla permessi e valore, poi scrive con `writeAnswersFrom` e sorgente `ai`.
- **La sorgente `ai`:** il vincolo di `questionnaire_answers.source` si allarga. Le colonne `ai_proposal_id` e `ai_edited` restano senza chiave esterna, perché la storia è immutabile. La risposta corrente ha `ai: {proposal, edited}`.
- **Quando una proposta decade:** ogni risposta scritta porta a `superseded` le proposte aperte di tutti sulla stessa domanda. L'attività `answers` porta `ai: true`.
- **Le evidenze** (`Definition.Highlights`): `score` se `points(nil)` ha un massimo maggiore di 0 con un peso maggiore di 0; `rules` se la chiave compare in `Condition.Keys()` di una derivazione. Sono nella vista come `highlights` anche senza AI.
- **Nel registro delle chiamate:** la chiamata ha la funzione `questionari`. Le decisioni (`QuestionnaireDecided`) sono righe `regia` con il modello `proposta:risposta_questionario` e l'esito `accepted_by_user` o `rejected_by_user`.

### API dei questionari precompilati
- `POST /api/v1/reviews/{ref}/ai-proposals` `{section}` → `{view, result: {section, proposed, no_source, remaining, sources, status}}`.
  - Errori: `ai.disabled` o `ai.not_configured` (409), `ai.questionnaire_nothing` (422), `validation.reviews.section_unknown` e `validation.reviews.section_hidden` (422), 403 se la persona non può compilare la sezione.
  - Non pubblica eventi in tempo reale, perché le proposte le vede solo chi le chiede.
- `POST /api/v1/reviews/{ref}/ai-proposals/decide` `{decisions: [{id, accept, value?}]}` → `{view}`.
  - Accetta da 1 a 200 decisioni.
  - Funziona anche con l'AI spenta, perché è una decisione della persona. Con l'AI spenta l'interfaccia non mostra le proposte.
- `GET /api/v1/reviews/{ref}` contiene anche:
  - `highlights` (domanda → `score`, `rules`);
  - `ai_proposals`, solo quelle di chi guarda;
  - `answers[k].source = "ai"` con `ai`;
  - `history[].ai_edited`.

### Interfaccia
`web/src/pages/ReviewsAI.tsx` contiene `SectionAI` (in `sectionAside`) e `ProposalBox` (in `questionFooter`). Per la modifica `ProposalBox` riusa `QuestionField` con `idPrefix`. Ogni domanda ha l'ancora `#domanda-<chiave>`, dove portano i link alle risposte confermate. I testi sono in `ai-questionari.ts`, `errors-ai-questionari.ts` e `lavoro/questionari-ai.ts`.

### Fornitore finto
`internal/devtools/fakeai/questionari.go`:
- per ogni domanda la risposta confermata della stessa domanda, con confidenza alta;
- per una scelta singola, il fatto con la stessa chiave, se coincide con un'opzione, con confidenza «alta» che Regia riporta a media;
- con «inventa» nel testo della domanda, una fonte che non esiste.

## Resa delle proposte (`internal/ai/yield.go`, ondata 0)

`Service.Yield(tx, days)` (30, 90 o 365; altrimenti `ai.yield_days_invalid`) conta le proposte nate dopo `now() - days` e restituisce per funzione `created`, `accepted` (comprese le modificate), `edited`, `discarded`, `pending`, `failed`, `acceptance_rate` (accettate su accettate + scartate), `calls`, `cost_usd` e `cost_per_accepted`, più il totale. I campi nulli vogliono dire «la fonte non lo sa».

| Fonte | Funzioni | Stati |
|---|---|---|
| `ai_proposals` (`feature` vuota = `assistente`) | assistente, client MCP, `bozze` | `applied` → accettata, `rejected` → scartata, `pending`, `failed`; `edited` nullo |
| `questionnaire_ai_proposals` | `questionari` | `accepted` ed `edited` → accettate, `edited` → modificate, `discarded`, `proposed` → in attesa; `superseded` non conta |
| `test_case_ai_proposals` (0150) | `casi_test` | come i questionari, più `failed` → non riuscita |
| `impact_ai_proposals` (0156) | `impatti` | come i casi di test; `edited` = creato con un altro tipo di intervento |
| `ai_calls` con `provider = 'regia'` e `model like 'proposta:%'` | solo `classificazione` e `grc` (`decisionOnlyFeatures`), che non conservano le proposte | `accepted_by_user`, `rejected_by_user`, `error` → non riuscita; `pending` nullo |

Le decisioni delle altre funzioni sono anche nel registro, ma non si leggono da lì: si conterebbero due volte. Il costo è la somma di `ai_calls.cost_usd` della funzione nel periodo; `calls` esclude le righe `regia`. Le funzioni che propongono (`proposingFeatures`) compaiono anche senza dati, prima delle altre e nell'ordine di `Features`. Interfaccia: `web/src/pages/AiYield.tsx` (`YieldPanel`), dentro `AiUsage.tsx`. Test: `internal/itest/ai_resa_test.go`.

## Casi di test dalla story (`internal/ai/testcases.go`, `internal/api/testing_ai.go`, ondata A)

Funzione `casi_test` (approfondito, senza strumenti). Migrazione `0150_casi_di_test_ai.sql`; test `internal/itest/ai_casi_test_test.go`, `web/e2e/ai-casi-test.spec.ts`.

- **Campo:** `criteri_accettazione` (testo, `settings.markdown = true`, `is_system`) sulla story, sezione «Accettazione». Lo aggiunge `work.Provision` (`provisionCriteria`, file `starter/work_fields_criteri.json`) se la chiave non c'è: tenant nuovi ed esistenti con `regia tenant provision`; un campo già presente, anche rinominato o archiviato, non si tocca. `FieldSettings.Markdown` vale solo per `text`; `web/src/fields.tsx` mostra il valore con `Markdown`.
- **Contesto** (`Service.TestCases`, letto con i permessi della persona, `Engine.Get` per ogni elemento): la story (titolo, fase, descrizione, criteri, fino a 4000 caratteri l'uno), fino a 20 requisiti (`requirement`) e bug collegati in tutte e due le direzioni (600 caratteri di testo), fino a 50 casi che la verificano (`verifies` dal caso alla story) con i primi 10 passi. Solo le story: altrimenti `ai.test_cases_story_only` (422).
- **Messaggio:** `testCasesSystem` più `testCasesTask` (marcatori `TestCasesSystemMarker` e `TestCasesTaskMarker`); i dati stanno fra `<dati origine="story">`, `<dati origine="collegati">` e `<dati origine="casi_esistenti">`, mascherati. Risposta JSON `{"casi":[{"titolo","precondizioni","passi":[{"azione","atteso","dati"}],"motivo","confidenza"}]}`.
- **Controlli di Regia:** testi smascherati e tagliati, al massimo 20 passi per caso e 6 casi; scartati (e contati in `skipped`) i casi senza titolo, senza passi con un'azione o con il titolo di un caso esistente o di un'altra proposta (`normTitle`: minuscole, solo lettere e cifre); confidenza `alta`, `media` o `bassa`.
- **Proposte:** `test_case_ai_proposals` (story, posizione, titolo, precondizioni, passi, motivo, confidenza, stato `proposed|accepted|edited|discarded|superseded|failed`, `case_id`, `error`, autore). Una nuova richiesta della stessa persona per la stessa story porta le aperte a `superseded`. Le legge solo chi le ha create (filtro su `created_by`).
- **Decisione** (`tmAIDecide` nell'API): per ogni accettata, in una transazione sua, `testmgmt.CreateCase` con lo spazio della story (o `space`), `folder_id`, passi e `Verifies: [story]`; `edited` se titolo, precondizioni o passi cambiano; un errore di validazione o di permesso diventa `failed` con il motivo, senza fermare le altre. `Service.TestCasesDecided` aggiorna gli stati e registra in `ai_calls` le righe `regia` con il modello `proposta:caso_di_test` (`accepted_by_user`, `rejected_by_user`, `error`).
- **Stato:** `casi_test` in `Status.features` quando la funzione ha un modello; il riquadro compare solo con la funzione pronta, nella scheda «Test» (modulo acceso) di una story, a chi ha `testing.write`.

### API dei casi di test dalla story (sotto `/api/v1/testing`: con il modulo spento `module.disabled`)

- `POST /api/v1/testing/ai/proposals` `{"element"}` → `{story, story_id, space_key, existing, skipped, proposals, status}`; serve `testing.write` (403), poi i controlli dell'AI (`ai.disabled` 409, budget…).
- `GET /api/v1/testing/ai/proposals?element=KEY` → le proposte aperte della persona.
- `POST /api/v1/testing/ai/proposals/decide` `{"element","space","folder_id","accept":[{"id","title","preconditions","steps"}],"discard":["id"]}` → `{created:[{id,case_id,case_key,title,edited}], failed:[{id,title,error}], discarded, proposals}`; senza niente da decidere `validation.testing.ai_nothing`. Le proposte già decise, di altri o inesistenti si ignorano.

### Interfaccia e fornitore finto

`web/src/pages/test/AiCaseProposals.tsx` dentro `CoverageBlock.tsx` (titolo sempre modificabile, «Modifica» apre precondizioni e passi; i passi lasciati vuoti il server li ignora); client in `testingApi.ts` (`aiOpen`, `aiPropose`, `aiDecide`), testi in `i18n/{it,en}/ai-casi-test.ts`. `internal/devtools/fakeai/casitest.go`: un caso per ogni riga di elenco dei criteri (confidenza alta, due passi), uno di regressione per ogni bug collegato (media), uno dal titolo se non c'è altro (bassa); in più il titolo del primo caso esistente in maiuscolo e un caso senza passi, che Regia deve scartare.

## Regressione per rischio (`internal/ai/regression.go`, `internal/api/testing_regression.go`, ondata B)

Funzione `regressione` (rapido, senza strumenti, facoltativa). I candidati e il punteggio li calcola la gestione dei test senza AI (`testmgmt.RegressionCandidates`, vedi [test-management.md](test-management.md#regressione-per-rischio-0151)); qui c'è solo l'ordine con la spiegazione.

- **Messaggio** (`Service.Regression`): `regressionSystem` più `regressionTask` (marcatori `RegressionSystemMarker` e `RegressionTaskMarker`); fra `<dati origine="ciclo">` il ciclo con applicazione, versione, finestre dei servizi e numeri dei cambiamenti, fra `<dati origine="candidati">` una riga per caso con chiave, titolo, punteggio e motivi (`RiskReason.Describe`, in italiano), mascherati. Risposta `{"ordine":[{"caso","motivo"}]}`.
- **Controlli di Regia:** solo le chiavi dei candidati, una volta; motivo smascherato e tagliato a 300 caratteri; i candidati non citati restano in fondo nell'ordine del punteggio (`reorder` nell'API). Un errore della chiamata non toglie la proposta: `ai_error` con il codice e l'ordine del punteggio.
- **Proposte:** `test_regression_proposals` (migrazione 0151) con `ai = true` e `ai_reason`. La resa conta solo quelle (`yield.go`: «modificate» non noto, -1). Le decisioni vanno nel registro con `RegressionDecided` (righe `regia`, modello `proposta:regressione`).
- **Stato:** `regressione` in `Status.features`; la pagina usa `ai_ready` della risposta per il testo d'aiuto.
- **Fornitore finto** (`internal/devtools/fakeai/regressione.go`): prima i candidati con «fallito» nei motivi, poi per punteggio; motivo «Da rieseguire: » più il primo motivo; in più una chiave inventata (`NONCE-999`) che Regia deve scartare.

Test: `internal/itest/test_regressione_test.go`, `web/e2e/test-regressione.spec.ts`.

## Impatti dalla richiesta (`internal/ai/impacts.go`, `internal/api/demand_ai_impacts.go`, ondata C)

Funzione `impatti` (approfondito, senza strumenti). Migrazione `0156_impatti_proposti_ai.sql`; test `internal/itest/ai_impatti_test.go` (`TestAIImpatti`, anche la prova all'indietro), `web/e2e/ai-impatti.spec.ts`.

- **Fonti** (`impactsContext`, una transazione in lettura con il membro; tutto con i permessi della persona):
  - la richiesta (`Engine.Get`, solo `business_request`, altrimenti `ai.impacts_request_only` 422) con unità (`ext_demand.requesting_unit_id`) e richiedente (ruolo `requester`);
  - gli asset citati (`concerns`, ognuno con `CanRead`) e le applicazioni che li compongono o li usano (`composed_of`, `uses`);
  - il catalogo: `Arch.Applications` meno le dismesse (categoria `done` o `cancelled`), ognuna con `CanRead`; capability (relazioni con `ea_category = 'capability'`, 8 per applicazione) e dipendenze fra applicazioni del catalogo (`depends_on` o `ea_category = 'dependency'`, nei due versi). Se sono più di 150 restano prima quelle legate da asset e richieste simili, poi le già impattate, poi per parole in comune con la richiesta (`searchWords`);
  - le richieste simili con almeno un impatto, al massimo 8: `similar` (testo, come l'analisi alla creazione), poi le 5 più recenti dello stesso richiedente e le 5 della stessa unità, ognuna con `Engine.Get`; i loro impatti non annullati si leggono da `ext_impact` e si citano solo le applicazioni del catalogo visibile;
  - gli impatti della richiesta (non cancellati, anche annullati): si escludono.
- **Messaggio:** `impactsSystem` più `impactsTask` (marcatori `ImpactsSystemMarker` e `ImpactsTaskMarker`); fra `<dati origine="richiesta">`, `"asset_citati"`, `"gia_impattate"`, `"catalogo"` e `"richieste_simili"`, mascherati. Risposta `{"impatti":[{"applicazione","motivo","fonti":[…],"intervento","confidenza"}]}`.
- **Controlli di Regia** (`checkImpacts`): l'applicazione si cerca per chiave o codice del catalogo visibile; scartate (e contate in `skipped`) le inesistenti, le già impattate, i doppioni, quelle con la sola fonte `dipendenze` e oltre le 8. Fonti: `testo` e `catalogo` se il modello le cita; `asset` e `simili` le aggiunge Regia quando le trova (con il dettaglio: nomi degli asset, chiavi delle richieste); `dipendenze` vale solo verso un'applicazione impattata o proposta con un'altra fonte. Senza fonti riconoscibili la fonte è `catalogo`. Confidenza `alta` solo con `asset` o `simili`, altrimenti al massimo `media`; tipo di intervento fra `new`, `change`, `config`, `decommission`, `none` (altrimenti `change`).
- **Proposte:** `impact_ai_proposals` (richiesta, applicazione, posizione, tipo di intervento, motivo, confidenza, `sources` jsonb `[{kind, detail}]`, stato `proposed|accepted|edited|discarded|superseded|failed`, `impact_id`, `error`, autore). Una nuova richiesta della stessa persona supera le aperte. Le legge solo chi le ha create.
- **Decisione** (`impAIDecide` nell'API): per ogni accettata, in una transazione sua, `architecture.CreateImpact` con l'applicazione e il tipo di intervento (quello della proposta o quello scelto: allora `edited`); un errore diventa `failed` con il motivo, senza fermare le altre. `Service.ImpactsDecided` aggiorna gli stati e registra le righe `regia` con il modello `proposta:impatto`.
- **Visibilità:** `impatti` in `Status.features` quando la funzione ha un modello; il riquadro (`web/src/pages/AiImpactProposals.tsx`, dentro `TechnicalAnalysis` di `Analysis.tsx`) compare con la funzione pronta, l'architettura accesa (`moduleOn`) e `can_edit` dell'analisi. Le rotte controllano lo stesso (`impAIGate`: modulo `architecture` spento → `module.disabled` 404, poi `Arch.Analysis` e `CanEdit`, altrimenti 403). La proposta e la prova non pubblicano l'evento «changed» (`events.go`); la decisione sì.
- **Prova all'indietro** (`Service.BacktestImpacts`): le richieste più recenti con almeno un impatto non annullato, visibili a chi la lancia, al massimo `limit` (20; oltre 100 `ai.backtest_limit`). Per ognuna `proposeImpacts` con `backtest`: gli impatti non si mostrano né si escludono e sono la verità (non annullati); la chiamata si registra con la funzione `impatti_prova` (stesso modello di `impatti`, `FeatureImpactsBacktest`) e niente si salva in `impact_ai_proposals`. Per richiesta: veri, proposti, trovati, mancati, in più, costo (`CostCached`); totali con richiamo (trovati/veri) e precisione (trovati/proposti), token e costo; un errore di budget, AI spenta o non configurata ferma la prova (`stopped`). `Text` è il riepilogo in italiano.
- **Fornitore finto** (`internal/devtools/fakeai/impatti.go`): le applicazioni degli asset citati (alta), quelle delle richieste simili (alta), quelle con una parola del nome di almeno cinque lettere nel testo (fonti testo e catalogo, «alta» che Regia riporta a media), quelle che dipendono da una già proposta (solo dipendenze, scartate); in più la prima già impattata e `APP-999`, che Regia scarta.

### API degli impatti dalla richiesta (sotto `/api/v1/demand/requests/{ref}`: con il demand spento `module.disabled`)

- `POST …/ai-impacts` → `{request, request_id, skipped, read: {assets, catalog, similar, impacted}, proposals, status}`; poi i controlli dell'AI (`ai.disabled` 409, budget…).
- `GET …/ai-impacts` → le proposte aperte della persona.
- `POST …/ai-impacts/decide` `{"accept":[{"id","change_kind"}],"discard":["id"]}` → `{created:[{id, impact_id, impact_key, application, edited}], failed:[{id, application, error}], discarded, proposals}`; senza niente da decidere `validation.demand.ai_impacts_nothing`. Le proposte già decise, di altri o inesistenti si ignorano.
- `POST /api/v1/ai/backtest/impacts` `{"limit"}` (`tenant.admin`, anche con un token) → `{model, requests, with_errors, truth, proposed, found, recall, precision, cost_usd, input_tokens, output_tokens, stopped, rows:[{request, title, truth, proposed, found, missed, extra, cost_usd, error}], text}`; con `Accept: text/plain` solo `text`. La scadenza di scrittura si allunga a un'ora.

## Server MCP (`internal/ai/mcpserver`)

- **SDK.** `github.com/modelcontextprotocol/go-sdk` (v1.8.0): `mcp.NewStreamableHTTPHandler` **senza sessioni** (`Stateless`, risposte JSON), un `mcp.Server` per richiesta con gli strumenti di chi chiama. `DisableLocalhostProtection`: l'accesso è il token nell'intestazione, non un cookie, e la protezione rifiuterebbe le richieste di un proxy inverso sulla stessa macchina.
- **Accesso.** `/api/v1/mcp` (`api.MCPPath`), solo con un token API (`Authorization: Bearer myt_…`; la sessione del browser non basta: 401 con `WWW-Authenticate`). Il token vale nel suo tenant con i permessi attuali del membro ridotti a quelli del token. Il middleware lascia passare i POST dei token di sola lettura solo su questo percorso: il server espone loro solo le letture (e `proposte`). Spento (`ai_settings.mcp_enabled`): 403 `ai.mcp_disabled`.
- **Strumenti.** Quelli di `tools.Services.List()` così come sono, con le annotazioni MCP (`readOnlyHint` per le letture), più `proposte` (lettura), `conferma` (`destructiveHint`) e `rifiuta`. Le letture restituiscono il testo dello strumento (dati fra `<dati>`) con i link `…/e/<chiave>` e `structuredContent.elementi`. Le scritture fanno `Prepare` e salvano una proposta **senza conversazione** (`ProposeMCP`): la risposta dice l'identificativo e che non è applicata. `conferma` chiama `Service.Decide`, che rifà `Apply` con i permessi di adesso.
- **Registro.** Ogni chiamata è una riga di `ai_calls` con `feature = 'mcp'`, `provider = 'client'`, `model = 'strumento:<nome>'`, zero token e costo, l'impronta dell'input, gli elementi citati, la durata e l'esito (`error_code`: `input`, `not_found`, `forbidden`, `validation`…). Le decisioni entrano come `accepted_by_user`/`rejected_by_user` con `model = 'proposta:<strumento>'`.
- **Conservazione.** Le proposte MCP ancora lì dopo `retention_days` giorni dalla creazione si cancellano con le conversazioni scadute.
- **OAuth** per i client MCP non c'è ancora (rimandato dopo l'ondata 3): i client che lo richiedono passano da `mcp-remote` con l'intestazione (vedi [ai-mcp.md](../ai-mcp.md)).

## API

Lettura e modifica delle impostazioni: `tenant.admin`; le modifiche solo da una sessione (non con un token API), come le integrazioni.

- `GET /api/v1/ai/status` (tutti): `enabled`, `ready`, `tools`, `model`, `masked`, `budget`, `retention_days`.
- `GET|PUT /api/v1/ai/settings`: impostazioni, fornitori (senza chiavi), tipi disponibili con i modelli proposti, funzioni, budget.
- `POST /api/v1/ai/providers`, `PATCH|DELETE /api/v1/ai/providers/{id}` (con `region`, `project_id`, `aws_access_key_id`, `aws_secret_access_key`, `aws_session_token`, `service_account_json` per i cloud), `GET /api/v1/ai/providers/{id}/models` (verifica la chiave o l'indirizzo e elenca i modelli), `POST /api/v1/ai/providers/{id}/test` con `{"model"}` facoltativo → `{ok, models, model, no_tools, latency_ms}`.
- `GET /api/v1/ai/usage?month=AAAA-MM`: totali, per funzione, per persona, per modello, ultime 100 chiamate.
- `GET /api/v1/ai/yield?days=30|90|365` (stessi permessi del consumo): resa delle proposte per funzione, vedi «Resa delle proposte».
- Assistente (tutti, con i propri permessi): `POST /api/v1/ai/ask` con `{"question", "conversation_id"}` (in SSE con `Accept: text/event-stream`), `GET /api/v1/ai/conversations[/{id}]`, `DELETE /api/v1/ai/conversations/{id}`, `POST /api/v1/ai/proposals/{id}/confirm|reject`.
- Assistente nella scheda (tutti, con i propri permessi): `POST /api/v1/ai/card`, `/card/insert`, `/card/triage`, `/card/links` (vedi sopra).
- Domande sul grafo (tutti): `POST /api/v1/ai/graph` con `{"question"}` → `{query, explanation, valid, corrected, first_query, first_error, error, status}`.
- Server MCP: `/api/v1/mcp` (protocollo MCP, trasporto HTTP «streamable»), solo con un token API.
- Impostazioni: `mcp_enabled` in `GET|PUT /api/v1/ai/settings`.

Errori: `ai.disabled` (409), `ai.not_configured` (409), `ai.budget_exhausted` (429), `ai.budget_insufficient` (429, la chiamata da sola supererebbe il budget), `ai.provider_error` (502, `params.reason` con il codice del fornitore), `ai.mcp_disabled` (403), `auth.token_required` (401, server MCP senza token), più i codici di validazione `ai.*`.

## Aggiungere un adattatore

Un fornitore nuovo è un package in `internal/ai/<nome>` che implementa `ai.Provider` e si registra in `aiKinds` (`internal/api/ai.go`). I passi:

1. **Tipo.** `Register() ai.Kind` con `Key` (anche nel vincolo `ai_providers_kind_check`: serve una migrazione nuova che lo ridefinisca), `New`, `NeedsKey`/`NeedsURL`/`OptionalURL` (con `DefaultURL` e `URLSuffix`), `External` (i dati escono: mascheramento, salvo indirizzi locali), `Tools` (tutti i modelli sanno usare strumenti), `Cloud` (`aws`/`gcp` se servono regione e credenziali del cloud: `cleanCloud` e il modulo web le gestiscono già), `Proposed` (modelli per i livelli, solo se verificati sulla documentazione ufficiale, con il listino in `listPrices`).
2. **`New(cfg ai.ProviderConfig)`.** Usa solo ciò che c'è in `cfg` (chiave o credenziali in `APIKey`, `BaseURL`, `Region`, `ProjectID`) e `cfg.HTTPClient`, che ha la politica di rete dei connettori: niente variabili d'ambiente, file o credenziali del server. Senza credenziali restituisci un `ProviderError` con codice `auth`.
3. **`Chat`.** Traduci i messaggi neutri: testo, chiamate di strumenti (`ToolCall` con id, nome e input JSON) e risultati (`ToolResult`, da ricollegare alla chiamata). Ciò che il fornitore vuole indietro invariato (ragionamento cifrato, firme, blocchi nativi) va in `Message.Native` e si rimanda così com'è nel giro successivo. Riempi `Stop` (`StopToolUse` se ci sono chiamate, `StopMaxTokens`, `StopRefusal` per i filtri), i token (`InputTokens` è tutto l'input, compresa la cache; `CacheReadTokens`/`CacheWriteTokens` se il fornitore li dà) e `Model`. Usa `ai.EffortOf(req)` per il ragionamento (`low`, `medium`, `high`) e traducilo nel parametro del fornitore; una risposta del modello senza contenuto non va rimandata nel giro successivo (Gemini la rifiuta).
4. **Errori.** Mai la risposta grezza: `ProviderError{Status, Code, Msg}` con i codici del registro (`auth`, `forbidden`, `model_not_found`, `rate_limit`, `quota`, `tools_unsupported`, `bad_request`, `provider_down`, `network`, `bad_response`); per gli adattatori HTTP `wire.StatusError` li fa già. Il web traduce il codice con `ai.reason.<codice>`.
5. **Capacità facoltative.** `ai.Streamer` (testo a pezzi, poi lo stesso messaggio di `Chat`; uno streaming che si interrompe è un errore `network`), `ai.TokenCounter` (conteggio con l'API del fornitore, usato per il budget; altrimenti la stima), `ai.Tester` se `Models` non interroga il servizio. In `Models` segna `Tier` sui modelli proposti e `Tools`/`Size` se il servizio li dichiara.
6. **SDK o HTTP.** Preferisci l'SDK ufficiale del fornitore se è mantenuto e leggero; misura il binario (`CGO_ENABLED=0 go build -ldflags "-s -w"` prima e dopo) e, se pesa troppo, usa l'API HTTP documentata con `internal/ai/wire`, prendendo i nomi dei campi dall'SDK ufficiale. Licenza compatibile con AGPL e `make licenses-report`.
7. **Test** senza chiavi vere né rete: un `httptest.Server` che risponde nel formato del fornitore, anche in streaming e con chiamate di strumenti; controlla ciò che esce (intestazioni, corpo, niente segreti nell'indirizzo) e gli errori. Testi del modulo e del motivo nel catalogo (`web/src/i18n/{it,en}/ai-ondata6.ts`: `ai.kind.<key>`, `ai.kind.<key>.help`, `ai.kind.<key>.url`).

## Fornitore finto

Registrato solo con `regia serve --dev` e nei test (`aiKinds(dev)`), come i finti connettori. Con un modello qualunque segue regole semplici, utili agli e2e: «commenta DEM-1: testo» propone un commento, una chiave nella domanda si legge, altrimenti cerca le parole; dopo i risultati elenca gli elementi trovati. Con il modello `scenario:<nome>` segue le risposte programmate:

```go
fakeai.Program("maschera",
	fakeai.Step{Calls: []fakeai.Call{{Name: "leggi", Input: map[string]any{"elemento": "DEM-3"}}}},
	fakeai.Step{Text: "Il referente è [persona-1].", InputTokens: 80, OutputTokens: 5})
// ... impostazioni con deep.model = "scenario:maschera"
reqs := fakeai.Requests("maschera") // ciò che è «uscito» verso il fornitore
```

`Step.Err` simula un errore del fornitore, `Step.Refuse` un rifiuto. Con le istruzioni della scheda («Lavori sulla scheda di un elemento») il finto a regole risponde ai compiti (`CardSummaryMarker`, `CardGapsMarker`, `CardTriageMarker`, bozze): riassunto con chiave, titolo, fase e il primo collegamento; una domanda aperta per ogni commento con «?» (e un elemento inventato se il contesto contiene «inventa»); duplicati con almeno due parole del titolo in comune, il valore di un campo se il testo nomina l'opzione, gli asset nominati nel testo. Implementa anche `ai.TokenCounter`. Con le istruzioni del GRC (`ai.GRCSystemMarker`, `internal/devtools/fakeai/grc.go`) propone i controlli o le evidenze con almeno due parole in comune (copertura piena da tre), una mancanza per il primo requisito del controllo, scrive la bozza con la struttura chiesta (con gli strumenti prima chiama `cerca` con la prima parola del titolo e poi cita ciò che ha trovato) e, per la notifica, i campi 2.4, 2.7 e 3.33 dai dati dell'incidente più due campi che non doveva scrivere; con «inventa» nei dati cita apposta elementi o requisiti inesistenti. Con le istruzioni delle domande sul grafo (`fakeai.GraphMarker`) il finto a regole traduce: la query fra apici inversi nella domanda, se c'è; altrimenti parole note («richieste», «aperte», «applicazioni»…) diventano clausole. «critiche» produce apposta un campo inesistente, che il giro di correzione toglie. Il finto implementa anche `ai.Streamer`. Il suo elenco dei modelli ha `finto-senza-strumenti` (`Tools: false`), che la prova di connessione segna; nell'analisi alla creazione propone anche i valori degli elenchi del form il cui nome compare nel testo (anche dopo il numero di una scala, «3 · Probabile»).

## Conservazione

`Service.Run` (avviato da `serve.go`, ogni ora) chiama `PurgeExpired`: cancella in ogni tenant le conversazioni ferme da più di `retention_days` giorni (con messaggi e proposte). Poi `PurgeWiki` applica lo stesso numero di giorni alla storia e alle pagine tolte delle wiki (sezione «Wiki personale»). Il registro delle chiamate resta: non ha il contenuto.

## Provare

```bash
go test ./internal/ai/... ./internal/platform/textextract && go test ./internal/itest -run 'TestAIFondamenta|TestAIMCP|TestAIOndata2|TestAIOndata6|TestAITriageFormFields|TestAIScheda|TestAIWiki|TestAIGRC|TestAITriageAltriTipi|TestQueryRelazioni|TestQueryImpatti|TestAuditChiavePerTenant'
cd web && pnpm exec playwright test e2e/ai.spec.ts e2e/ai-ondata2.spec.ts e2e/ai-scheda.spec.ts e2e/ai-wiki.spec.ts e2e/ai-grc.spec.ts e2e/ai-ondata6.spec.ts
```

In sviluppo: Configurazione → Intelligenza artificiale → Aggiungi fornitore → «Fornitore finto», scegli un livello, accendi l'AI e apri «Chiedi all'assistente» dal menu (anche in modo «Domanda sul grafo»).

Il server MCP in sviluppo, con un token creato nel profilo e l'interruttore acceso:

```bash
curl -s http://127.0.0.1:8080/api/v1/mcp -H "Authorization: Bearer $REGIA_TOKEN" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

Oppure con l'ispettore ufficiale: `npx @modelcontextprotocol/inspector`, trasporto «Streamable HTTP», indirizzo `/api/v1/mcp` e l'intestazione `Authorization`.
