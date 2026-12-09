# Dossier e requisiti sul progetto

Due cose collegate: le risposte dei questionari si legano ai dati dichiarati una volta sola (il dossier), e i
requisiti nascono anche sul progetto e sui work package, non solo sulla richiesta e sugli impatti.

## Dossier: una domanda legata a un dato

Nel modello del questionario una domanda può avere `dossier: "<chiave>"`: la chiave di un campo che esiste sul
progetto, sul work package, sulla richiesta o sull'impatto, oppure un dato dell'applicazione (`applicazione.<nome>`,
sola lettura, letto da `ext_application`).

- **Dove si cerca il dato.** Prima sul work package (o sull'impatto), poi sul progetto (o sulla richiesta). Il
  primo che ha il campo vince. I dati dell'applicazione vengono dall'applicazione toccata dal work package o dall'impatto.
- **Compatibilità.** Il tipo del campo deve andare d'accordo col tipo di domanda (sì/no con booleano, scelta con
  elenco, numero con numero e così via). Il salvataggio e la pubblicazione del modello rifiutano un dato che non
  esiste o non è compatibile. `GET /api/v1/review-config/dossier-fields` elenca i dati che si possono usare.
- **All'apertura** la domanda si precompila dal dato. La scheda (`View.Dossier`, per domanda) mostra la fonte
  (con l'elemento), il valore, se la risposta è diversa dal dato e se si può riprendere il dato.
  `POST /api/v1/reviews/{ref}/dossier/refresh` rilegge i dati e precompila le domande ancora vuote (o ancora quelle
  precompilate).
- **Scrittura.** Se il dato è vuoto e la domanda ha una risposta, la risposta compila il dato (scrittura di sistema,
  origine «valutazione VAL-n»). Un dato già pieno non si sovrascrive mai.
- **Da rivedere.** Se un dato cambia, le valutazioni concluse (non sostituite) che lo usavano si segnano da rivedere,
  con il dato, la domanda, prima e dopo. Non si segna la valutazione che ha scritto il dato, né quando il nuovo valore
  coincide con la risposta. L'aggancio è `eng.OnFieldsChanged` (campi di elemento) e `eng.OnApplicationChanged`
  (dati dell'applicazione, chiamato da `architecture.UpdateApplication`). Il fatto `valutazioni_da_rivedere` conta le
  valutazioni da rivedere su richiesta, impatto, progetto e work package. Il team le trova nella coda `revisit` della inbox.
  `POST /api/v1/reviews/{ref}/revisit/clear` `{"note": "..."}` toglie il segno: la nota è obbligatoria (massimo 10000 caratteri)
  e resta nella storia e nell'audit. Possono farlo il team, il referente, il responsabile e l'amministratore.

Esempio di domanda: `{"key":"cloud","label":"Usa il cloud?","type":"yes_no","dossier":"usa_cloud"}`.

## Derivazione `catalog`

Una regola del questionario con `kind: "catalog"` accende voci di un catalogo di requisiti pubblicato:

```json
{"key": "r1", "when": "dati: yes", "kind": "catalog", "catalog": "cat_prj", "baselines": ["base"], "items": ["P2"]}
```

La regola non ha testo, titolo, metodo, controllo né categoria: li prende dalla voce. Il salvataggio e la pubblicazione
verificano che il catalogo abbia una versione pubblicata e che baseline e voci esistano. Le proposte si vedono nella scheda
(`catalog_proposals`) mentre si risponde; alla conclusione (esito favorevole o con prescrizioni) le voci accese
diventano requisiti con origine catalogo e la relazione «nasce da» la valutazione. Una voce accesa da più regole nasce
una volta sola. Le baseline si accendono senza guardare la loro condizione (`when`): l'hanno già decisa le risposte.

## Requisiti sul progetto e sul work package

- Un requisito di **progetto** sta sul progetto e ha una cella (applicabilità) su ogni work package attivo del progetto.
  Uno di **work package** sta sul progetto con la cella sul solo work package.
- `ext_requirement.request_id` può essere vuoto; il progetto è in `project_id`, il work package in `work_package_id`
  (vincolo: almeno uno tra richiesta, impatto, progetto). Un requisito nato da una valutazione di progetto ha come richiesta,
  se c'è, la prima richiesta confluita nel progetto.
- Creazione a mano: `POST /api/v1/elements/{PRJ|WP}/requirements`; baseline: come per le richieste (`applyBaselines`
  per progetto e work package).
- Copertura e fatti di copertura anche su progetto e work package; la matrice del progetto ha le colonne dei work package.
  La matrice della richiesta non include più i requisiti dei progetti.
- Il cancello e `UnappliedCount` contano anche i work package dei progetti legati alla richiesta, per la stessa
  applicazione.
- **Deroghe senza richiesta.** `ext_exception.request_id` ora può essere vuoto: una deroga su un requisito di progetto
  senza richiesta usa `project_id` (almeno uno dei due), e il progetto fa da sponsor.

## Rimasti dell'ondata 1

- L'evento `review:<tipo>` scatta anche sul work package (e sull'impatto).
- `answer:<domanda>` nei campi di uscita è controllato contro il modello pubblicato: la domanda deve esistere e il
  tipo del campo essere compatibile (`validation.reviews.output_answer_unknown` e `output_answer_type`).
