# Glossario e stile dell'interfaccia in inglese

Per chi traduce i testi (passo 2 di `replica/lingua.md`). L'italiano è la sorgente; l'inglese segue questo glossario. Il vocabolario italiano fisso è in `replica/design.md`, sezione «Vocabolario e lingua».

## Termini

| italiano                                  | inglese                          | note                                                                                                               |
| ----------------------------------------- | -------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| elemento                                  | item                             | il termine generico per tutto ciò che si traccia; mai «card» né «object»                                           |
| richiesta                                 | request                          | la domanda che entra nel portafoglio; mai «business request»                                                       |
| Story, Epic                               | Story, Epic                      | restano uguali                                                                                                     |
| Governance                                | Governance                       | nome della sezione di menu e delle sue pagine                                                                      |
| organo                                    | board (governance body)          | «board» da solo è anche la lavagna del lavoro: nelle pagine di governance scrivere «governance board» al primo uso |
| graduatoria                               | ranking                          |                                                                                                                    |
| budget dell'anno                          | budget of the year               | il totale di un esercizio; non «plafond»                                                                           |
| budget dell'area                          | area budget                      | i soldi assegnati a una divisione o a un reparto; non «stanziamento»                                               |
| approvato, ordinato, speso, resta         | approved, ordered, spent, left   | le quattro parole dei soldi di un lavoro, sempre queste; non «impegnato», «consuntivo», «residuo»                  |
| impatto                                   | impact                           | solo per l'analisi d'impatto, non come nome di un elemento                                                         |
| Solo se…                                  | Only if…                         | condizioni di processi e regole                                                                                    |
| fase                                      | stage                            | del processo di un elemento; non «status» né «state»                                                               |
| passaggio                                 | transition                       | da una fase all'altra                                                                                              |
| regola                                    | rule                             | le regole dei processi e dell'applicabilità                                                                        |
| deroga                                    | waiver                           | non «exception»; anche per il gate di rilascio, non «override»                                                     |
| controllo (di un passaggio)               | check                            | la condizione da superare per un passaggio di fase; non «gate»                                                     |
| gate di rilascio                          | release gate                     | solo DevSecOps: il via libera della pipeline prima del deploy                                                      |
| spostare le richieste alla versione nuova | move requests to the new version | non «migrare»                                                                                                      |
| prescrizione                              | directive                        |                                                                                                                    |
| programma                                 | programme                        | unità che riunisce il lavoro di più unità attorno a un obiettivo; non «area di lavoro»                             |
| perimetro                                 | scope                            | il programma o l'unità che si sceglie in testata per restringere gli elenchi                                       |
| Il mio reparto / I miei reparti           | My department / My departments   | le unità che la persona guida, anche divisioni o team; «Il mio programma» se guida solo programmi                  |
| incarico                                  | assignment                       | un ruolo dato a una persona, a un gruppo o a un'unità, su organizzazione, unità o oggetto; non «permesso»          |
| unità principale                          | primary unit                     | l'unità di cui una persona fa parte per prima; può arrivare dal reparto dell'IdP                                   |
| team valutatore                           | reviewing team                   | l'unità dell'albero che dà le valutazioni di un tipo: valuta chi ne fa parte; non «gruppo»                         |
| riorganizzazione                          | reorganisation                   | spostamenti e chiusure di unità preparati in bozza e applicati in una data                                         |
| accesso d'emergenza                       | emergency access                 | incarico temporaneo che una persona si attiva da sé, poi riesaminato                                               |
| riverifica                                | retest                           | prova della correzione                                                                                             |
| riserva di collaudo                       | acceptance condition             | impegno residuo accettato dal business                                                                             |
| anomalia                                  | defect                           | segnalazione funzionale collegata al bug del team                                                                  |

Un termine nuovo va aggiunto prima qui e nella tabella di `replica/design.md`, poi usato.

I nomi dei **tipi** (richiesta, rischio, incidente…) non sono testi del prodotto: sono dati del tenant. Si leggono sempre da `useTypeNames()` (`web/src/api/typesApi.tsx`), che li chiede all'API nella lingua della persona. Non scriverli a mano nel catalogo.

Sigle e nomi propri non si traducono: DORA, NIS2, ISO 27001, GDPR, TOTP, SSO, OIDC, WCAG, Regia, GitHub, GitLab, Story, Epic, WIP, ID.

## Stile

- **Inglese americano** (organization, color, canceled, license), non britannico.
- **Frasi brevi**, voce attiva, seconda persona («Your organization requires…», non «The organization requires…»). Niente «please».
- **Maiuscole solo a inizio frase**, anche nei pulsanti, nelle intestazioni, nelle etichette e nelle voci di menu: «Create token», «Save appearance», non «Create Token». Le eccezioni sono i nomi propri e le sigle.
- **Pulsanti: un verbo all'imperativo**, senza punto: «Save», «Revoke», «Accept invitation». Non «Click to save».
- **Messaggi di errore: dicono che cosa è andato storto e che cosa fare**, in una o due frasi, con il punto: «The link has expired. Ask for a new one.»
- **Puntini di sospensione** «…» (un solo carattere) per le azioni in corso: «Saving…», «Loading…».
- **Virgolette**: nell'inglese le curve “ ” dove l'italiano ha «caporali»; negli attributi e nel codice restano quelle dritte.
- **Date, numeri, importi e durate non si scrivono nel catalogo**: si passano come parametro, già formattati con `fmtDate`, `fmtNumber`, `fmtCurrency`, `fmtDuration` (`web/src/i18n/format.ts`).
- **Plurali**: una voce con le forme `one` e `other` (e `zero` se serve), parametro `{count}`. In inglese «1 day», «2 days»; non scrivere «day(s)».
- **Genere e articoli**: l'italiano concorda («Nuova richiesta», «Nuovo rischio»); in inglese il testo non cambia. Per i titoli con il nome del tipo c'è `newLabel()` in `typesApi.tsx`, che lo sa fare nelle due lingue.
- **Non spezzare le frasi** in più voci da incollare nel codice: l'ordine delle parole cambia da una lingua all'altra. Una frase intera con segnaposto `{nome}`; se dentro c'è del JSX, il componente `<Trans>` (`web/src/i18n/Trans.tsx`).

## Esempi

| italiano                                             | inglese                                                      |
| ---------------------------------------------------- | ------------------------------------------------------------ |
| Accedi                                               | Sign in                                                      |
| Il link non è valido, è scaduto o è già stato usato. | The link isn't valid, has expired, or has already been used. |
| Nessun token in questa organizzazione.               | No tokens in this organization.                              |
| {count} giorni                                       | `{ one: "{count} day", other: "{count} days" }`              |
| Salvataggio…                                         | Saving…                                                      |
