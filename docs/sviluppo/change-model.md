# Modelli di change standard

Un modello di change standard dice, una volta per tutte, quando un change si può autorizzare senza una riunione: una condizione sui fatti del change e della sua applicazione, una finestra in cui eseguirlo, una scadenza e una percentuale di change da rivedere a campione. Lo scrive chi gestisce i cambiamenti, lo approva il CAB, lo revoca il CAB (anche dopo un incidente). Guida per chi usa: [change-modelli](../change-modelli.md). Il change che lo usa è in [change.md](change.md); il CAB è in [governance-bodies.md](governance-bodies.md).

## Codice
- Pacchetto `internal/modules/changemodel`:
  - `changemodel.go`: costanti, `Register`, fatti del modello, `Provision`, `ResolveModel`;
  - `definition.go`: `Definition`, `ModelWindow` (finestra), validazione e anteprima della condizione, scrittura della definizione;
  - `service.go`: `Get`, `List`, `Create`, `Update`, `ExpireDue`, `ModelView`;
  - `check.go`: `Check` e `CheckAt`, la valutazione di un modello su un change, con il perché in una frase;
  - `revoke.go`: proposta di revoca (`ProposeRevocation`, `RevokeProposal`), collegamento da un incidente (`OnIncidentLinked`), decisione del CAB;
  - `compose.go`: punti automatici dell'ordine del giorno del CAB;
  - `starter/change_model_standard.json`: processo di partenza.
- Rotte in `internal/api/cab.go` (`cabInit`): `GET|POST /api/v1/change-models`, `POST /change-models/preview`, `GET|PATCH /change-models/{ref}`, `POST /change-models/{ref}/revocation`. Passare da una fase all'altra usa le transizioni generiche degli elementi.
- Collegamenti: `change.Service.ConnectModels` imposta `change.ModelCheck` (fatto `modello_standard_valido`); `risk.UseChangeModels` fa arrivare qui i collegamenti tra incidente e change.
- Migrazioni: `0324_modelli_change_standard.sql` (tabella `ext_change_model`), `0326_approvazione_modello_change.sql`, `0424_cab_revisioni.sql`.
- Web: `web/src/pages/cab/ModelliStandard.tsx`, client `web/src/cabApi.ts`; rotta `/configurazione/change/modelli`. Testi: `web/src/i18n/{it,en}/cab-modelli.ts`.

## Modello
- **Elemento:** tipo `change_model` (estensione `ext_change_model`, modulo `grc`), spazio `CAB`, prefisso chiavi `MCS` (MCS-1…).
- **`ext_change_model`:** condizione (testo del linguaggio delle regole, massimo 4000 caratteri), finestra (giorni 1-7, da, a, fuso; il fuso predefinito è `Europe/Rome`), `valid_until` (data), `sample_rate` (percentuale) e i dati della proposta di revoca (`revoke_proposed_at`, `revoke_reason`, `revoke_incident_id`, `revoke_proposed_by`).
- **Processo di partenza** (`change_model_standard`): Bozza → In approvazione → Approvato; fuori percorso Revocato e Scaduto. Da Approvato, Revocato e Scaduto si torna a Bozza. Cancello: la condizione deve essere scritta.
- **Politica «Approvazione del modello standard»:** stage «In approvazione», un passo con l'organo `cab`. Esiti: approva → Approvato, respingi o rinvia → Bozza.
- **Relazione** `caused_by_change` (incidente → change), creata in `Provision`.
- **Fatti del modello** (per gate e politiche): `condizione`, `scadenza`, `scaduto`, `campione`, `revoca_proposta`.
- **Permessi:** `element.write` per creare, modificare e proporre la revoca. La lettura passa dal permesso degli elementi.

## Regole
- **Quando un modello vale** (`Check`): è «approvato» (stato nella categoria `done`), non scaduto, senza revoca proposta, con una condizione non vuota vera sui fatti del change; se ha una finestra, il change deve averne una e il suo inizio deve cadere dentro. Il risultato è `ok` più una frase del perché. Un modello che non esiste dà `ok` falso, non un errore.
- **Fatti usati dalla condizione:** quelli del change (campi a scelta con il loro nome) più quelli aggiunti da `change.conditionFacts`: `applicazione.criticita`, `applicazione.esposizione`, `cve_bloccanti_aperte`, `deroghe_aperte`, `controlli_pipeline_verdi`; `change.checkModel` li prende senza rientrare nel controllo del modello.
- **Modifica:** la definizione si cambia solo in una fase di categoria `todo` (bozza). Un modello approvato non si modifica: si riapre come bozza e il CAB lo approva di nuovo. Riaprirlo cancella la proposta di revoca.
- **Separazione dei compiti:** chi ha proposto il modello non lo approva (`SeparateRequester` sul soggetto `change_model`).
- **Anteprima:** `PreviewCondition` valuta la condizione sui change esistenti (al massimo 500) e risponde «oggi vera per N su M»; una condizione non valida non è un errore HTTP, la risposta dice perché. `ValidateCondition` controlla la sintassi e che i fatti citati esistano.
- **Scadenza:** `ExpireDue` porta in «Scaduto» gli approvati con `valid_until` passata. Lo fanno la lista dei modelli e la composizione dell'ordine del giorno del CAB.
- **Revoca:**
  - si propone solo per un modello approvato, con una motivazione (massimo 2000 caratteri), una volta sola;
  - da quel momento il modello non vale per i change nuovi;
  - se un incidente è collegato a un change autorizzato con la via `standard`, la proposta parte da sola (`OnIncidentLinked`);
  - decide il CAB in seduta: «approvata» porta il modello in «Revocato», «respinta» chiude la proposta e lo mantiene, «rinviata» non cambia nulla.
- **Ordine del giorno del CAB** (solo organi di tipo `cab`): alla convocazione entrano le proposte di revoca; i change autorizzati da un modello e arrivati in produzione dall'ultima seduta (`sample_size` a sorte per il controllo a campione, gli altri per informazione); le emergenze autorizzate dal CAB ristretto, finché una seduta non ha deciso la revisione a posteriori.

## Prove
- Integrazione: `internal/itest/change_templates_test.go`, `change_templates_real_test.go` (e `change_authorized_test.go` per la via `standard`).
- Browser: `web/e2e/delivery/cab.spec.ts`, `cab-indipendente.spec.ts`; `web/e2e/delivery/change.spec.ts`.
