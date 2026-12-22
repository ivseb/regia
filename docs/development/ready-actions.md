# Azioni pronte

Configurazione delegata: chi gestisce un'area (sicurezza, architetture, PMO, legale) non è tecnico. Le azioni pronte sono le cose che chiede più spesso, ognuna in poche domande, con un'anteprima in frasi e la conferma. Sul modello di [Coinvolgi un team](involve-team.md). Guida per chi usa: [Azioni pronte](../ready-actions.md).

## Principi

- **Solo funzioni che esistono già.** Un'azione non scrive mai nelle tabelle di configurazione: compone `SaveDraft` e la pubblicazione del motore, `SaveTemplateDraft` e `PublishTemplate` delle valutazioni, `SaveVulnPolicy`, `SetRequirementApplicability`. Lo stesso codice dell'editor.
- **Il permesso è quello dell'oggetto**, non `process.admin` fisso. L'attore non viene mai promosso: i controlli (`requireProcess`, `requireTemplate`, `CanConfigure` di DevSecOps, `grc.admin`) stanno dentro le funzioni composte e rispondono 403 per un oggetto che la persona non gestisce.
- **L'anteprima esegue davvero** le modifiche in una transazione che poi si annulla: non può divergere dalla conferma. Non scrive niente, nemmeno l'audit.
- **Oggetto sensibile = quattro occhi.** La scrittura finale passa da `s.fe.SubmitOrApply` sulla voce già registrata (`process_publish`, `requirement_applicability`). Chi non amministra l'organizzazione crea una proposta; le frasi lo dicono («Questa modifica richiede l'approvazione di un secondo responsabile…»); la risposta porta `proposal_id` e il link a `/settings/proposals/{id}`. L'amministratore applica subito (audit «senza seconda approvazione», come per le altre voci).
- Una bozza aperta nel processo o nel questionario blocca l'azione (non si pubblica il lavoro di qualcun altro). Dopo una proposta la bozza resta: è ciò che il secondo responsabile approva.

## Struttura (`internal/api/todo/ready_actions*.go`)

| File | Contenuto |
|---|---|
| `ready_actions.go` | registro `readyActions()`, rotte, gestore comune (transazione, anteprima che si annulla, audit), `editProcess`, azione 1 |
| `ready_actions_others.go` | azioni 2, 3, 4, 5 |
| `ready_actions_texts.go` | testi lato server it/en (`azione.*`), nella lingua di chi conferma |

Rotte (per chiunque abbia un'organizzazione attiva; il permesso lo decide l'oggetto):

- `POST /api/v1/ready-actions/{nome}/preview`
- `POST /api/v1/ready-actions/{nome}`

Stessa forma del corpo. Risposta (`azioneResult`): `action`, `sentences` (le frasi), `warnings`, `needs_approval`, `proposal_id` (solo alla conferma), `applied` (è la conferma), `links` (`{kind, key, extra}`: `process`, `template`, `proposal`, `vulns`, `requirement`), `data` (numeri e chiavi, anche nell'audit).

Audit: `azione_pronta.<nome>` con `input`, `result`, `needs_approval`, `proposal_id`. Etichette it/en in `configurazione-registro-azioni-pronte.ts`; l'area in `internal/platform/audit/area.go` (un prefisso per azione, perché le aree sono diverse).

### Come si aggiunge un'azione

1. Backend: una funzione `func (e *azioneEnv) nome(raw json.RawMessage) (*azioneResult, error)` e una riga in `readyActions()`. `azioneInput[T]` legge il corpo (rifiuta i campi sconosciuti), `e.t(chiave, P{…})` traduce, `res.say(frase)` aggiunge una frase. Per i processi usa `e.modificaProcesso(ref, note, func(w *engine.Workflow) error)` e poi `e.frasiProcesso(res, pe)`: salva la bozza, calcola la regola di transizione, pubblica via `process_publish` e racconta lo spostamento. Per una voce sensibile diversa usa `e.s.fe.SubmitOrApply(…)` e `e.approvazione(res, sub)`.
2. Se l'oggetto è nuovo, registrare la voce in `internal/api/configuration/four_eyes_entries.go` (vedi [quattro occhi](four-eyes.md)).
3. Testi: `ready_actions_texts.go`; etichetta dell'audit (it/en); prefisso in `area.go`; errori `errors-azioni-pronte.ts`.
4. Frontend: un modulo in `web/src/pages/guided/ReadyActions.tsx` (`FORMS[nome]`, chiama `onBody(corpo | null)`), il nome in `readyActionsModel.ts`, i testi in `settings-ready-actions.ts`, la voce in `configHub/questions.ts` e `configHub/configIndex.ts` (permessi e `areas`), il percorso del modulo in `modules.ts`, e il link nella pagina dell'oggetto (`AzioneLink` / `AzioniOggetto`).

## Le cinque azioni

| Azione | Funzioni composte | Permesso | Quattro occhi |
|---|---|---|---|
| `domanda`: aggiungi o togli una domanda nel questionario | `Template`, `SaveTemplateDraft`, `PublishTemplate` | `CanConfigure` sul modello (`review_template`: responsabile dell'area, del modello o del team valutatore) | no |
| `campo`: rendi obbligatorio un campo da una fase | `ProcessMeta`, `SaveDraft`, `PreviewPublish`, `process_publish` | `requireProcess` (responsabile del processo) | sì, se la bozza ha passaggi con approvazione (`Applies` di `process_publish`) |
| `indietro`: passaggio per tornare indietro | `ProcessMeta`, `SaveDraft`, `DefaultTransitionRule`, `PreviewPublish`, `process_publish` | `requireProcess` | come `campo` |
| `sla`: giorni di SLA per una gravità | `GetVulnPolicy`, `PreviewVulnPolicy`, `SaveVulnPolicy` | `devsecops.admin` (anche come incarico dell'area) | no (la politica delle vulnerabilità non è una voce sensibile) |
| `norma`: la norma vale anche per l'applicazione | `Requirement`, `SetRequirementApplicability` via `requirement_applicability` | `grc.admin` | sì |

Dettagli:

- **`campo`.** Il campo è uno di quelli del tipo (`ProcessMeta.Fields`, anche personalizzati). Si aggiunge un controllo (gate) `richiesto_<campo>` con la condizione `<campo>: presente` ai passaggi che **entrano** nella fase (stessa semantica dell'obbligo «da una fase» dei campi personalizzati). Se nessun passaggio entra nella fase l'azione rifiuta (`validation.ready_action.field_no_step`). Il testo del controllo sta nel gate, quindi chi prova a entrare senza il campo vede «Compila “X” per passare a “Y”».
- **`indietro`.** Aggiunge un passaggio `{from: [X], to: Y, roles}` (ruoli come nell'editor; vuoto = chi modifica la richiesta). Rifiuta il passaggio che c'è già e le fasi uguali. La pubblicazione usa `DefaultTransitionRule(prev, next)`: le fasi iniziali e quelle di cui `ChangedExits` vede cambiare le uscite (qui X) passano alla versione nuova. L'anteprima conta le richieste per fase dal piano di `PreviewPublish` (anche le richieste ferme in una fase iniziale, che passano comunque). Vedi «Pubblicazione che sposta le richieste toccate» in [delegated-configuration.md](delegated-configuration.md).
- **`sla`.** Cambia una riga (o una casella, con la criticità) della matrice; il resto della politica resta. «Quante vulnerabilità cambiano scadenza» somma le aperte nelle caselle cambiate (`PreviewVulnPolicy`).
- **`norma`.** `SetRequirementApplicability` sostituisce tutte le decisioni a mano del requisito: l'azione rilegge quelle esistenti (non le righe calcolate dalle regole) e aggiunge la nuova. Se per quell'applicazione c'era «non si applica» o «da valutare», la sostituisce e lo dice.
- **`domanda`.** Tipi: sì/no, testo, scelta singola (da 2 a 20 risposte). La domanda va nell'ultima sezione o in quella scelta. Togliere una domanda citata da altre (visibilità, prescrizioni) è rifiutato.

## Interfaccia

- `web/src/pages/guided/ReadyActions.tsx`, route `/settings/actions/$name?oggetto=&fase=`: due passi (domande, conferma) con le scelte che restano al passo indietro; selettori solo `OptionSelect`/`EntitySelect`, e solo gli oggetti che la persona può configurare (`can_edit`). Quando c'è una proposta il pulsante dice «Conferma e proponi» e la pagina finale porta il link alla modifica.
- Impostazioni («Cosa vuoi fare?»: `configHub/questions.ts`, con `areas` per i responsabili d'area) e indice (`configHub/configIndex.ts`).
- Pagina dell'oggetto: `AzioniOggetto` nel dettaglio del processo, `AzioneLink` nella configurazione delle valutazioni, delle vulnerabilità e nel pannello di un requisito normativo.
- Testi: `settings-ready-actions.ts`, `casa-ready-actions.ts`, `errors-azioni-pronte.ts`, `configurazione-registro-azioni-pronte.ts` (it/en).

## Test

- `internal/itest/configuration_ready_actions_test.go`: per ogni azione l'anteprima che non scrive (versioni, bozza, proposte, audit), la conferma, il 403 per chi gestisce un altro oggetto, l'audit; per `campo` il delegato che crea una proposta, il proponente che non approva, il secondo responsabile che approva e il controllo che poi blocca davvero; per `indietro` la richiesta ferma che passa alla versione nuova; per `norma` la proposta con il link e il valore che cambia solo dopo l'approvazione.
- `web/test/ready-actions.test.ts` (chi vede quali azioni), `web/e2e/devsecops/ready-actions.spec.ts` (dalle Impostazioni e dalla pagina del processo, anche a 375 px).

## Limiti noti

- Una proposta lascia la bozza aperta: finché il secondo responsabile non decide, un'altra azione sullo stesso processo è rifiutata (`draft_open`).
- `campo` lavora sui campi del tipo; i fatti di altri moduli (ruoli, fatti calcolati) si scrivono ancora nell'editor.
- Le richieste ferme in fasi di cui non cambiano le uscite restano sulla loro versione (regola predefinita): per spostarle serve la migrazione di sempre.
