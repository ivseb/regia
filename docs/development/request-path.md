# Percorso della richiesta e «Cosa faccio adesso»

## Percorso della richiesta
Chi amministra o usa Regia deve vedere subito dove si trova una richiesta, chi è coinvolto, che lavoro ne nasce e cosa succede dopo. Migrazioni: nessuna.

**Endpoint** (`internal/api/demand/request_path.go`, rotta registrata da `requestPathRoutes` tramite `internal/api/demand/routes.go`)
- `GET /api/v1/elements/{ref}/path`: sola lettura, una transazione con permessi e RLS di chi chiede. Vale per `business_request` e per `impact`; per gli altri tipi risponde 422 (`validation.request_path.of_request`).
- Risposta: `phases` (fatte, attuale, prossime; le fuori percorso restano marcate `off_path`), `reviews` (aperte e chiuse, con tipo e team), `approvals` in attesa, `impacts` per team, `delivery` (epic e avanzamento delle story, da `work.Service.DeliveryOf`), `next` (passaggi dalla fase attuale con motivi di blocco, valutazioni obbligatorie aperte e approvazioni che si aspettano), `triggers` (regole del processo `enter:<fase>` dei passaggi in avanti), `todo` («Cosa faccio adesso»).
- Tutto è calcolato dai dati configurati: le fasi e i passaggi vengono dal motore (`Phases`, `Available`), le regole dalla versione di processo in uso dall'elemento (`process_versions.definition`), e una regola con `when` sui fatti della richiesta si valuta con `ElementFacts` (`when_met`); la condizione propria dell'azione, valida per ogni impatto, resta in `action_when`. I tipi di valutazione citati dalle regole prendono il nome da `review_types`.
- `todo`: prima ciò che tocca a chi guarda (`decide`, `compile_review`, `exam_review`, `advance`, `unblock`, `create_epic`), poi ciò che si aspetta (`wait_approval`, `wait_review`, `wait_team`, `wait_work`), `nothing` se non c'è niente. Il client sceglie il testo dal `kind`; i nomi sono dati del tenant.

**Interfaccia**
- `web/src/pages/demand/RequestPath.tsx` (`PercorsoPanel`), inserito in `ElementPage.tsx` sopra le schede. Una sola richiesta (`web/src/api/requestPathApi.ts`).
- Sul telefono il pannello è una riga chiusa (fase e cosa tocca a te) che si apre al tocco, così la scheda sotto resta in vista; con spazio è sempre aperto. La linea delle fasi va a capo, nessuno scroll orizzontale.
- Testi in `i18n/{it,en}/path.ts`, errore in `errors-percorso.ts`.

## Spiegazione dei termini
`web/src/components/help.tsx`: `<Term k="impatto">impatto</Term>` sottolinea la parola e mostra una frase semplice al mouse, al focus da tastiera o al tocco (resta aperta finché non si tocca di nuovo o si preme Esc). È un pulsante, il testo è un `role="tooltip"` collegato con `aria-describedby`, ed è `fixed` e contenuto nello schermo. Il glossario è in `i18n/{it,en}/help.ts` (`help.term.<k>`): richiesta, fase, valutazione, impatto, epic, story, approvazione, regola, processo, versione. Un termine nuovo: aggiungerlo a `TERMS` in `help.tsx`, le frasi e il nome (`help.name.<k>`) nel catalogo e la voce nel glossario di `docs/how-it-works.md`. Accanto alle intestazioni c'è anche il «?» (`TermHint`): vedi [Visita guidata](guided-tour.md).

## Ritorno alla richiesta

Il progetto può riportare la richiesta al business («non fattibile così») dalla scheda del progetto. Il modulo è `internal/modules/sendback`; la migrazione 0313 aggiunge `demand_settings` (fase di ritorno), `demand_returns` (ritorni, con decisione, nota e autore) e `project_budget_returns` (restituzioni, sotto `app_finance()`).

La fase di ritorno è un'impostazione del demand: senza scelta vale «Da ridecidere» se il processo la ha (starter delle organizzazioni nuove), altrimenti l'azione risponde `validation.sendback.not_configured`. I passaggi da e verso la fase sono di sistema e tracciati; se il processo non li prevede la risposta è `validation.sendback.transition_missing`. La fase è fuori percorso: la coerenza progetto-richiesta non la segnala come ritardo.

**Variazione con soldi.** Se la richiesta (o il progetto) ha un budget approvato, `decideVariation` crea una domanda in `budget_asks` con `internal/modules/finance/asks`, riporta la richiesta nella fase di partenza e non tocca la stima. Il pacchetto scrive per conto del business una nuova versione del budget (quella in vigore più la differenza) e la invia; chi ha chiesto risulta tra chi l'ha preparata, quindi non la firma. Se l'invio non riesce la bozza si annulla e la domanda resta `to_send` con il codice dell'errore. Senza budget approvato, o senza il servizio, resta il giro dell'approvazione della richiesta. I giorni stanno nella vista `days_to_plan` finché il piano non ha una baseline nuova o chi pianifica non li segna come fatti.

**Chi chiude.** `demand_settings.business_closes` (di partenza vero) manda la chiusura al business: `close-return` risponde `validation.sendback.business_closes` e la proposta è un ritorno con `{"close": true}`, `outcome = close_proposed`. `close` in `GET /projects/{ref}/return` dice il modo (`direct`, `propose`) e il perché.

API: `GET/PUT /demand/settings`, `GET/POST /projects/{ref}/return`, `GET /projects/{ref}/close-preview`, `POST /projects/{ref}/close-return`, `POST /projects/{ref}/return/plan-updated`, `GET /portal/requests/{ref}/return`, `POST /portal/requests/{ref}/return/decide`.

## Test
`go test ./internal/api/demand -run 'TestPhaseLine|TestNextSteps|TestBuildTodo'` (logica pura); `web/e2e/interface/path-panel.spec.ts` (coerenza con valutazioni, impatti e fasi; pannello; termini da mouse e tastiera; impatto; telefono; inglese).

## Firma di progetto nel portale Business

Per un utente di tipo `requester`, un collegamento a `/e/{chiave}` può arrivare al portale con la chiave di un progetto. Quando la ricerca della richiesta non lo trova e il tipo o la posta confermano il progetto, [PortalRequestPage.tsx](../../web/src/pages/portal/PortalRequestPage.tsx) mostra la scheda di firma nel portale. Evita un nuovo rinvio alla pagina interna.

`PortalDecisions.tsx` filtra i passi assegnati alla persona per quella chiave. Il collaudo (`test_acceptance`) apre `/portal/signature/{step}`. Una risposta positiva senza passi mostra il messaggio di assenza di decisioni. Un errore di lettura deve restare distinguibile da una lista vuota.

Nel collaudo con `web/e2e/demand/portal-decisions.spec.ts` e `web/e2e/demand/portal-project.spec.ts` verifica sia la decisione dello sponsor sia il ritorno al portale senza passi aperti. Il riepilogo del progetto rimane raggiungibile dalla [richiesta](../guide/02-requests.md).
