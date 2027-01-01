# API del budget gerarchico

Questo file descrive ciò che il backend espone (passi 1-3: organizzazione, stanziamenti, fine periodo e trasferimenti). I client TypeScript sono [orgApi](../web/src/api/orgApi.ts) e [budgetApi](../web/src/api/budgetApi.ts). Le strutture dati sono in [organizationTypes](../web/src/api/organizationTypes.ts) e [allocationTypes](../web/src/api/allocationTypes.ts).

Convenzioni:
- Tutti gli importi sono **centesimi** nella valuta base del tenant.
- Gli errori di validazione sono `422` con `field` e `detail` in italiano (da mostrare così come sono); `403` se manca il permesso, `404` se il nodo non esiste **o non si vede**.
- Le rotte `/org/*` e `/budget/*` le può chiamare ogni membro del tenant: ciò che vede lo decide il database, ciò che può fare il servizio (tabelle sotto).
- Ogni scrittura finisce nell'audit.

## Chi vede e chi può

Visibilità, applicata dalla RLS (tabelle `budget_allocations`, `budget_movements`, `allocation_transfers`) e non solo dall'API:

| profilo | vede |
| --- | --- |
| finanza (`finance.read`) | tutto, radice compresa |
| responsabile o referente finanziario di un'unità | i nodi della sua unità e di quelle sotto, e i nodi dei progetti che ne attingono |
| PM, assegnatario o sponsor di un elemento | il nodo del suo elemento |
| tutti gli altri | nessun importo (l'albero è vuoto) |

Il «responsabile» è la persona indicata come tale sull'unità (`manager_id`) o con il ruolo `manager` nell'unità; il responsabile di un'unità madre vede anche le figlie. Tariffe e costi da ore restano solo della finanza.

Scrittura:

| azione | chi |
| --- | --- |
| struttura (unità, persone, import) | `tenant.admin` o l'incarico «Gestore organizzazione» |
| plafond (radice), politica di fine periodo di un nodo, impostazioni, periodi, chiusura | `finance.write` |
| creare nodi, cambiare importi, ripartire sotto un nodo | `finance.write`, oppure il **responsabile** di quell'unità se `free_allocation` è attiva |
| spostare budget tra due aree | `finance.write`, oppure il responsabile di un'unità sopra o uguale al nodo di partenza (vedendo entrambi i nodi) |
| chiedere altri soldi per un'area | il responsabile di quell'area o di una sopra, e `finance.write` |
| collegare un budget di progetto a un nodo | `finance.write` |

I campi `can_allocate` e `can_edit` di ogni nodo dicono già cosa può fare chi chiama.

## Organizzazione

| metodo e percorso | note |
| --- | --- |
| `GET /api/v1/org/units?q=&limit=&archived=1` | albero in ordine di visita (padre prima dei figli) con `depth`, `path`, `members`, `children`. `q` cerca in nome e codice (elenco piatto col percorso); `limit` predefinito 500 |
| `POST /api/v1/org/units` | `{name, parent_id?, kind?, code?, manager_id?, expires_on?}` → 201. `kind`: `company`, `division`, `department` (predefinito), `program` (con `expires_on`). I team compaiono nell'albero con `kind = team` ma si creano da `POST /api/v1/teams`. Il codice è unico nel tenant |
| `PATCH /api/v1/org/units/{id}` | `{name?, kind?, code?, manager_id?, archived?}`; `""` toglie codice o responsabile. Non si archivia un'unità con unità attive sotto |
| `POST /api/v1/org/units/{id}/move` | `{parent_id}` (`""` = in cima). Rifiuta cicli (anche un trigger del database) |
| `GET /api/v1/org/units/{id}/members` | persone con ruolo `manager`, `finance_ref` (referente finanziario) o `member` |
| `PUT /api/v1/org/units/{id}/members/{member}` | `{role}`: aggiunge o cambia il ruolo. Risponde con l'elenco aggiornato |
| `DELETE /api/v1/org/units/{id}/members/{member}` | 204 |
| `GET /api/v1/org/people?q=&limit=` | cerca una persona (nome o email) e restituisce le sue unità con il ruolo (il `manager_id` conta come `manager`) |
| `POST /api/v1/org/import/preview` | `{csv, delimiter?}` → anteprima senza scrivere: `rows[]` con `action` (`create`, `update`, `unchanged`, `error`), `message`, i conteggi e `sha256` del file |
| `POST /api/v1/org/import/confirm` | `{csv, sha256}`: stesso file dell'anteprima; applica solo se non ci sono errori |

CSV: intestazione obbligatoria con `nome`; colonne facoltative `codice`, `padre` (codice o nome di un'unità presente o del file), `tipo` (`società`, `area`, `reparto`, `ufficio`, `centro di costo` o le chiavi inglesi), `responsabile` e `referente` (email di un membro). Le unità si riconoscono per codice (o per nome, se manca il codice); reimportare lo stesso file non duplica. Separatore `,`, `;` o tab riconosciuto da solo.

Funzioni SQL (security invoker, usabili nelle policy): `org_subtree(unit)`, `managed_org_units(member)`, `visible_org_units(member)`, `managed_elements(member)`, `app_member()`.

## Impostazioni del tenant

`GET /api/v1/budget/settings` (ogni membro), `PUT` con `finance.write` (campi assenti invariati). Sono anche in `GET /api/v1/finance/overview` (`budget_settings`, più `periods`).

`approval_mode` dice come si approvano budget e richiesta: `together` (il predefinito) salta nella richiesta **solo i passi di chi ha già approvato il budget** (stesso ruolo, stesso organo o stessa persona) e li segna «Approvata insieme al budget…»; chi non l'ha approvato (per esempio il comitato, se la politica del budget non lo prevede) deve ancora decidere e la richiesta lo aspetta. Cronologia e registro (`approval.together_partial`) dicono chi è coperto e chi resta; se tutti sono coperti la richiesta si chiude da sola (`approval.together`). Con `separate` le due approvazioni restano distinte.

| campo | predefinito |
| --- | --- |
| `period_granularity` (`year`, `semester`, `quarter`, `month`) | `year` |
| `end_policy` (`return`, `carry`, `lapse`) | `return` |
| `transfer_threshold_cents` (`clear_threshold: true` per toglierla) | nessuna |
| `transfer_body_kind` (tipo di organo di governance, oppure `finance`: decide la finanza) | `investment_committee` |
| `free_allocation` | `true` |
| `warn_days` | 30 |

## Periodi

Uno stanziamento appartiene sempre a un periodo. Stati: `planning` → `open` → `closing` → `closed`. I periodi di un esercizio si creano da soli quando si salva un plafond (con la granularità del tenant); gli esercizi futuri nascono in `planning`.

| metodo e percorso | note |
| --- | --- |
| `GET /api/v1/budget/periods?fiscal_year_id=` | `items[]` con date, `status`, `days_to_close`, `root_id` (solo finanza) |
| `POST /api/v1/budget/fiscal-years/{id}/periods` | `{granularity?}` genera (o rigenera) i periodi; si cambia suddivisione solo se non c'è ancora nessuno stanziamento |
| `POST /api/v1/budget/periods/{id}/open` | da `planning` a `open` |
| `POST /api/v1/budget/periods/{id}/root` | `{amount_cents, reason?}` crea la radice e ne imposta il plafond |

Il plafond dell'esercizio (`fiscal_years.envelope_cents`, usato dalla graduatoria) resta uguale alla somma delle radici dei suoi periodi: con più periodi, salvare un plafond sull'esercizio lo divide in parti uguali la prima volta. Per i tenant esistenti la migrazione ha creato un periodo `open` per esercizio con la radice pari al vecchio plafond.

## Albero e nodi

`GET /api/v1/budget/tree?period_id=` → `{periods, period_id, items}`. `items` è già in ordine di visita (`depth`, `parent_id`, `children`); senza `period_id` restituisce solo i periodi. Un nodo ha:

- `kind`: `root` (plafond), `unit` o `element` (portafoglio, programma, progetto);
- `label`, `unit_code`, `manager_name`, `nature` (`capex`/`opex`), `funding_source_id`, `cost_category_id`, `end_policy` (eccezione per nodo, null = come il tenant), `note`, `archived`;
- i **numeri**, calcolati dalla stessa funzione ovunque: `allocated_cents` (stanziato = somma dei movimenti), `distributed_cents` (ripartito ai figli), `reserve_cents` (riserva = stanziato − ripartito), `committed_cents` (impegnato), `orders_cents`, `spent_cents` (speso, da `cost_rollups` nei mesi del periodo), `residual_cents` (residuo = stanziato − impegnato; negativo = sforamento), `forecast_cents`;
- `can_allocate`, `can_edit`, e per gli elementi `budgets[]` (budget di progetto che attingono dal nodo).

Definizioni: per un elemento l'impegnato è il maggiore tra il budget approvato collegato (le linee del periodo) e la somma di speso e ordini ancora da fatturare; per un'unità è la somma dei figli e dei budget che attingono da lei. Un «lavoro» è la richiesta con il progetto che la porta (`finance_work`): i costi di entrambi pesano sullo stesso budget e, se paga più di un'area, si dividono in proporzione al budget. Il forecast è la previsione pubblicata, altrimenti lo speso proiettato linearmente sul periodo, mai sotto l'impegnato; per un'unità è la somma dei figli.

| metodo e percorso | note |
| --- | --- |
| `POST /api/v1/budget/allocations` | `{period_id, parent_id, org_unit_id \| element_id, nature?, funding_source_id?, cost_category_id?, amount_cents, note?, reason?}` → 201. Un'unità sta sotto la radice o sotto una sua unità superiore; un elemento sotto un'unità o la radice; un destinatario (con natura e fonte) compare una volta per periodo |
| `GET /api/v1/budget/allocations/{id}` | il nodo con i numeri |
| `PATCH /api/v1/budget/allocations/{id}` | `{end_policy?, note?, archived?, cost_category_id?}`; `end_policy` solo la finanza (`""` = come il tenant). Si archivia solo un nodo a zero, senza figli attivi né budget collegati |
| `PUT /api/v1/budget/allocations/{id}/amount` | modifica in linea: `{amount_cents, reason?}` → `{node, parent}` (il padre con la nuova riserva; null se non è visibile a chi modifica) |
| `GET /api/v1/budget/allocations/{id}/movements` | storia del nodo: `kind` (`initial`, `allocate`, `transfer`, `return`, `carry`, `lapse`, `adjust`), `amount_cents` con segno, `balance_cents` progressivo, `reason`, chi e quando, `approval_request_id` |

Regole (le stesse del database, che le ripete a fine transazione come rete di sicurezza):
- la **somma dei figli non supera il padre**; l'importo di un nodo non è negativo;
- i movimenti sono **immutabili**: nessun UPDATE né DELETE, una correzione è un movimento di segno opposto;
- non si porta un elemento sotto il suo impegnato;
- le scritture sullo stesso albero sono serializzate (blocco del periodo): richieste concorrenti non superano mai la riserva;
- in `planning` e `open` scrivono tutti gli autorizzati, in `closing` solo la finanza, in `closed` nessuno.

## Dividere l'anno tra le aree

`PUT /api/v1/budget/periods/{id}/areas` salva insieme il budget dell'anno e gli importi delle aree: o valgono tutti, o nessuno.

- Corpo: `{envelope_cents?, areas: [{allocation_id | org_unit_id | fund_id, nature?, amount_cents}], assign?}`. `envelope_cents` assente lascia il budget com'è; un'area senza nodo si crea dall'unità, sotto la più vicina delle unità superiori che ha già un nodo, o sotto la radice. Il budget dell'anno lo cambia solo la finanza; chi guida un'area scrive gli importi di ciò che ha sotto.
- `assign: true` apre un periodo in `planning` e avvisa chi guida le aree con un budget (notifica `budget` con `event: "area_assigned"`, che sta anche in «Da fare» finché le unità sotto non hanno importi). Con il periodo già aperto l'avviso parte per ogni importo cambiato.
- `redivide: true` (solo la finanza) rifà la divisione di un periodo già aperto senza la soglia degli spostamenti; se l'esercizio ha budget approvati o il periodo ha spostamenti decisi o in attesa risponde 422 `validation.finance.year_in_use`.
- Risposta: `{period, notified, without_manager}`: chi è stato avvisato e quali aree con un budget non hanno un responsabile.
- Rifiuta (422) un'area che supera quella sopra o che scende sotto ciò che ha già diviso o approvato.

Il budget dell'anno tiene conto anche dei lavori senza area: il residuo della radice, qui e nella panoramica della Finanza, è al netto dei loro budget approvati e delle loro spese.

## Fondi, periodi di sblocco e soldi promessi

Il quadro è in [project-funds.md](project-funds.md).

- `GET /budget/periods/{id}/funds`: i fondi con i soldi del periodo, le promesse degli anni prima, i periodi di sblocco dell'esercizio (`release`), se nessuno ha ancora usato i soldi dell'anno (`unused`) e se chi chiama li gestisce.
- `POST /budget/funds`, `PUT` e `DELETE /budget/funds/{id}`: `{name, owner_id, body_id, propose_over_cents}`. `PUT` sostituisce tutti i campi. Un fondo in uso non si toglie.
- `PUT /budget/fiscal-years/{id}/release-periods`: `{periods: [{starts_on, ends_on}]}`, al massimo 24, dentro l'esercizio e con inizi diversi; possono sovrapporsi. Con l'elenco vuoto i soldi di quell'anno sono disponibili da subito.
- `POST /budget/promises/{id}/confirm`, `/remove` (`{note}`) e `/restore` gestiscono le promesse per gli anni successivi. Se il budget già approvato usa uno stanziamento diverso, la conferma restituisce 422 con codice `validation.finance.promise_payer_mismatch`. La promessa resta aperta.
- `GET /projects/{ref}/money` restituisce `years[].can_release` per ogni esercizio. Il campo `can_release` del progetto indica che il permesso vale per almeno un esercizio.
- `PUT /projects/{ref}/money/{year}` (`{installments: [{position, amount_cents}]}`) modifica le rate. `POST /projects/{ref}/money/{year}/release` (`{position}`) sblocca la prossima se le rate insieme coprono l'assegnato. Entrambe le operazioni richiedono il permesso per quell'esercizio (403 se manca).
- Le righe di un budget accettano `later: [{offset, amount_cents}]`, dove `offset` 1 è l'anno dopo quello del budget.

## Budget di progetto

- `POST /api/v1/finance/budgets` accetta `allocation_id` (nodo dell'elemento del budget, in un periodo dello stesso esercizio); revisioni e previsioni ereditano il nodo. Tutte le risposte dei budget hanno `allocation_id`.
- `PUT /api/v1/finance/budgets/{id}/allocation` `{allocation_id}` (`null` scollega), con `finance.write`.
- `GET /api/v1/budget/element-allocations?element_id=&fiscal_year_id=&budget_id=` (ogni membro) elenca le opzioni di collegamento: i nodi di un elemento (`element_id` è l'id o la chiave) nei periodi non chiusi dell'esercizio, non archiviati, **solo quelli che chi chiama vede** (la RLS). Con `budget_id` l'elemento e l'esercizio sono quelli del budget. Risposta `{items, linked_id, linked_hidden}`; `linked_hidden` dice che il budget attinge da un nodo che chi chiama non vede. Ogni voce ha `id`, `period`, `period_status`, `start_date`, `end_date`, `fiscal_year`, `path` (nomi dei nodi sopra, dalla radice, fino al primo che la RLS nasconde), `allocated_cents`, `others_cents` (impegnato dagli altri budget approvati sul nodo), `available_cents` (= stanziato − altri, può essere negativo), `mine_cents` (totale del budget nel periodo del nodo, 0 senza `budget_id`) e `linked`.
- I nodi del tree con un elemento hanno `budgets[]`: `id`, `kind`, `version`, `status`, `total_cents`, `element_key`, `element_title`, `committed_cents` (il totale se approvato e non previsione, altrimenti 0).
- L'**invio** e l'**approvazione** controllano che il totale del budget (le linee dei mesi del periodo, più quelle senza mese) stia nello stanziamento insieme agli altri budget approvati sul nodo; l'approvazione lo **impegna** (`committed_cents`). Chi decide l'approvazione non ha bisogno di vedere il nodo. Un budget senza `allocation_id` funziona come prima.
- `GET /api/v1/elements/{ref}/budget-asks`: i soldi chiesti in più per un lavoro approvato, dal business o con una change request, per chi può vederne i soldi. Ogni voce ha `status` (`to_send`, `submitted`, `approved`, `rejected`, `withdrawn`), `delta_cents`, `waiting_on` (chi deve firmare) e, se non è partita, `blocked` con il codice del motivo.
- `POST /api/v1/finance/budget-asks/{id}/send` riprova a inviare alla firma una domanda in stato `to_send`. Se lo stato è già cambiato, risponde con HTTP 422 e codice `validation.finance.ask_not_waiting`.
- `POST /api/v1/finance/budget-asks/{id}/close` chiude la domanda senza inviarla. La nota `note` è obbligatoria. Con la sola nota la domanda è respinta. Con `included: true` si indica che i soldi sono già in un budget approvato. Per entrambi i comandi servono i permessi di chi prepara i budget.
- `GET /api/v1/approvals/steps/{id}/budget-ask`: che cosa c'è dietro la versione che si sta firmando (motivo, importo e, se c'è, la change request che si approva con la stessa firma).

## Fine periodo

| metodo e percorso | note |
| --- | --- |
| `GET /api/v1/budget/periods/{id}/close-preview` | nodo per nodo: `policy`, `policy_source` (`tenant`/`node`), `remainder_cents`, `return_cents`, `carry_cents`, `lapse_cents`, `open_orders_cents` (ordini senza fattura), `over_cents` (soldi oltre il budget); totali, che contano una volta gli stessi soldi anche se salgono di più livelli; `open_commitments` (quante aree hanno ordini aperti o sono oltre il budget), `needs_approval`, `next_period_missing` (c'è un riporto ma manca il periodo dopo), `can_confirm`, `next_period` |
| `POST /api/v1/budget/periods/{id}/start-closing` | `open` → `closing`: da qui solo la finanza modifica gli stanziamenti |
| `POST /api/v1/budget/periods/{id}/close` | `{approve_carry?}`; con un riporto serve `approve_carry: true` (altrimenti 422) |
| `POST /api/v1/budget/periods/{id}/undo-close` | annulla l'ultima chiusura con movimenti opposti; se aveva passato dei soldi al periodo successivo, solo finché lì non ci sono ripartizioni (`allocate`, `transfer`, `adjust`) |
| `GET /api/v1/budget/periods/{id}/closures` | chiusure del periodo (`confirmed`/`undone`) |

Politiche, nodo per nodo dal basso: il «residuo» di un nodo è stanziato − ripartito ai figli (dopo le loro restituzioni) − impegnato proprio.
- **return** (predefinita): il residuo torna al padre (movimento `return` sul nodo, la riserva del padre cresce) e, se anche il padre chiude, sale fino alla radice, dove resta nel plafond del periodo;
- **carry**: il residuo esce dal periodo e passa allo stesso nodo del successivo (creato se manca, con i suoi antenati); escono e entrano anche gli antenati, così la regola dei figli vale in entrambi i periodi. È l'approvazione esplicita di chi chiude (`approve_carry`);
- **lapse**: come il riporto ma senza destinazione: il residuo si perde e resta nel registro (`lapse`).

Dopo la chiusura il vecchio `envelope_cents` dell'esercizio segue la somma delle radici.

## Spostamenti e richieste di altri soldi

- `GET /api/v1/budget/transfers?period_id=`: quelli che si vedono (`status`: `pending`, `approved`, `rejected`; `approval_kind`: `none`, `manager`, `body`).
- `POST /api/v1/budget/transfers` `{from_allocation_id, to_allocation_id, amount_cents, reason}` → 201. Stesso periodo; chi chiede deve vedere entrambi i nodi (tra aree che il responsabile non vede sposta la finanza). Da o verso un nodo superiore si muove ciò che non è ancora diviso: con la radice, la parte non assegnata dell'anno, può farlo solo la finanza. Disponibile = min(riserva, residuo) del nodo di partenza meno gli spostamenti in attesa.
- `POST /api/v1/budget/allocations/{id}/ask` `{amount_cents, reason}` → 201: altri soldi per un'area, chiesti a chi guida quella sopra o, se non c'è, alla finanza. È uno spostamento dal nodo superiore che vale solo dopo il sì. La disponibilità si controlla quando si approva, perché chi chiede non la vede.
- Chi decide, con il motore delle approvazioni (`GET /approvals/inbox`, passo «Spostamento di budget»):
  - importo sopra `transfer_threshold_cents`: l'organo `transfer_body_kind`, o la finanza se vale `finance`;
  - fino alla soglia, se sposta la finanza vale subito, e chi guida l'area che cede riceve un avviso (`event: "transfer_done"`);
  - fino alla soglia, se sposta un responsabile, decide quello del nodo comune più vicino (risalendo fino al primo nodo con un responsabile): se è la stessa persona, e `free_allocation` è attiva, vale subito;
  - se il nodo di partenza o di arrivo è un elemento, l'approvazione si aggancia a quello (`approval_element`); tra due aree sta da sola, con il titolo «Da → A»: si decide dalla scheda «Aree» della Finanza (il campo `approval` dell'elenco, con i passi) e da «Da fare», e nessun'altra richiesta resta bloccata. Non si approva «con condizioni», perché non c'è un elemento dove leggerle. Se decide un organo, non entra nell'ordine del giorno di una seduta: lo decidono i membri da «Da fare».
- All'approvazione si scrivono i movimenti `transfer` sul percorso dai due nodi fino al nodo comune (−X da una parte, +X dall'altra): nessun nodo di mezzo viola la regola dei figli.

## Avvisi

Il job giornaliero (`finance.RunDaily`, un minuto dopo l'avvio e poi ogni 24 ore) manda a ogni responsabile di un'unità con residuo, quando mancano `warn_days` giorni o meno alla fine di un periodo `open`/`closing`, una notifica di tipo `budget` (una sola per periodo e nodo): `payload` con `event: "period_closing"`, `period`, `node`, `node_id`, `residual_cents`, `days`. Testo: «Ti restano 40.000 € non impegnati in «S2 2027» (Direzione IT): il periodo si chiude tra 20 giorni». La notifica non ha elemento (`element_id` nullo).

## Passo 4: graduatoria per area, richiesta

- `GET /api/v1/portfolio/ranking?unit=&period=` (e `.csv`): restringe alle richieste dell'unità e di quelle sotto, e a quelle del periodo o senza periodo. Con unità e periodo il budget è il residuo dello stanziamento dell'unità (se lo si vede); la risposta ha `scope` e `budget_source.kind = "allocation"`.
- `PATCH /api/v1/demand/requests/{id}` accetta `requesting_unit_id` e `budget_period_id` (`""` li toglie); la vista della richiesta li restituisce con `budget_period`.
