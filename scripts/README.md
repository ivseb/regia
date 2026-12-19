# Script di sviluppo e di prova

Strumenti per chi lavora su Regia. Non entrano nel binario di produzione.

| Script | A cosa serve |
|---|---|
| `dev-seed.sh`, `dev-demo-*.sh` | dati di prova per lo sviluppo locale (organizzazione «demo», password locale) |
| `demo-access.py` | profili di prova per le verifiche di accessi e incarichi |
| `seed-insurance-company.py` | **dati sintetici per «Assicurazioni Prova SPA»** su un'istanza vera, solo con l'API pubblica (vedi sotto) |
| `check-*.mjs`, `gen-i18n.mjs`, … | controlli e generatori usati da `make check` e dalla CI |

## Dati sintetici di «Assicurazioni Prova SPA»

`seed-insurance-company.py` ripopola un'organizzazione di prova (per esempio quella dell'istanza `regia-test`) dopo un azzeramento dei dati, con una storia coerente di una compagnia assicurativa. Parla solo con l'API pubblica `/api/v1`, come farebbe una persona con l'accesso da amministratore: non tocca il database e non ha bisogno di nulla sul server. Solo libreria standard di Python 3.

### Cosa serve

- Python 3.10 o più recente.
- L'accesso di **un amministratore dell'organizzazione** (ruolo «Amministratore del tenant»). L'amministratore passa ogni controllo: dove agisce al posto di altri (approvazioni, passaggi con controlli non superati) lo script manda la motivazione `Dati sintetici di prova per Assicurazioni Prova SPA` e l'azione resta nel registro come «d'ufficio».
- La password si legge dalla variabile d'ambiente `REGIA_SEED_PASSWORD`, oppure la chiede al terminale. Non si scrive mai in un file né sulla riga di comando.
- L'organizzazione deve avere «demo» o «prova» nel nome o nell'identificativo; altrimenti lo script si ferma.
- Le **applicazioni devono esistere già**: lo script le legge (`GET /architecture/applications`) e le assegna ai ruoli della storia (sinistri, portale, app agenzie, polizze, pagamenti, data warehouse, accessi, tariffazione) riconoscendole dal nome o dal codice; se un nome non corrisponde usa la prima applicazione libera. Non ne crea e non le modifica. L'elenco scelto si stampa all'inizio, controllalo prima di scrivere.
- L'istanza **non deve poter inviare email**: le persone si creano con un link di primo accesso, e lo script si ferma se l'invio è attivo (`--allow-email` per procedere lo stesso). Gli indirizzi sono tutti `nome.cognome@assicurazioni-prova.test`.

### Come si lancia

Prima si guarda cosa farebbe, senza collegarsi a nulla:

```bash
python3 scripts/seed-insurance-company.py --offline
```

Poi, contro l'istanza, **in sola lettura** (legge e stampa le scritture che farebbe, senza eseguirle):

```bash
export REGIA_SEED_PASSWORD='…'
python3 scripts/seed-insurance-company.py --url https://regia-test.sbhouse.it --admin admin@esempio.test --slug assicurazioni-prova
```

Infine per scrivere davvero:

```bash
python3 scripts/seed-insurance-company.py --url https://regia-test.sbhouse.it --admin admin@esempio.test --slug assicurazioni-prova --apply
```

Opzioni:

| Opzione | Effetto |
|---|---|
| `--slug` | identificativo dell'organizzazione (predefinito `assicurazioni-prova`) |
| `--apply` | esegue le scritture; senza, tutto è solo lettura |
| `--offline` | nessuna connessione, dati finti: per rivedere le chiamate |
| `--only a,b` / `--skip a,b` | esegue solo (o salta) alcuni gruppi: `people`, `demand`, `projects`, `work`, `risk`, `change`, `devsecops`, `grc`, `reviews` |
| `--enable-dora` | accende la normativa DORA se è spenta, per classificare gli incidenti gravi (altrimenti quel passo si salta con una nota) |
| `--allow-email` | procede anche se l'istanza può inviare email |

Il gruppo `people` (persone, divisioni e reparti, incarichi sulle unità, team, applicazioni) gira sempre, perché gli altri ne hanno bisogno. Il passaggio del progetto richiede la decisione del comitato: se la richiesta non è ancora approvata il progetto nasce alla prossima esecuzione, che puoi ripetere quando vuoi.

### Si può rilanciare

Ogni elemento si cerca per nome o per titolo prima di crearlo (persone per email, team e unità per nome, richieste, rischi, change, incidenti, controlli per titolo esatto, rilasci per servizio e versione, evidenze automatiche per riferimento esterno, ore per persona e giorno). I passaggi di stato partono da dove l'elemento sta già, le approvazioni si decidono solo se ancora in sospeso. Dopo un errore a metà basta rilanciare con gli stessi argomenti. Le ore e i rapporti di avanzamento si riferiscono ai giorni più recenti: rilanciando un altro giorno se ne aggiungono di nuovi, senza duplicare quelli già scritti.

### La storia

| Area | Cosa crea |
|---|---|
| Persone | 23 persone inventate (direzione, demand, PMO, project manager, architetto, responsabili di team, sviluppatori, rischio, conformità, incidenti, sicurezza, release, finanza, audit, un richiedente di agenzia) con ruoli di sistema e gruppi già esistenti |
| Organizzazione | sei unità (Sinistri, Prodotti Vita e Danni, Canali e Agenzie, IT, Finanza, Rischio e Conformità) e tre team con bacheca: Sinistri e Liquidazione, Canali Digitali, Piattaforma e Infrastruttura |
| Demand | undici richieste in fasi diverse: in esecuzione, in pianificazione dopo il comitato investimenti, in attesa di approvazione, in prioritizzazione, in valutazione, in triage, inviata, bozza, sospesa, respinta, ritirata; con impatti sulle applicazioni, requisiti di business, stime e, per le approvate, un budget approvato |
| Governo | seduta straordinaria del comitato investimenti per la richiesta DORA; CAB con una seduta tenuta (decisioni e verbale) e una pianificata |
| Progetti | due progetti nati dalle richieste approvate, con project manager, scadenza, work package, attività, milestone (una raggiunta) e uno stato di avanzamento inviato |
| Lavoro e tempo | epic, storie, attività e bug sulle bacheche, sprint in corso, due settimane di ore per nove persone e due settimane sul foglio ore dell'amministratore |
| Rischi | quattro fornitori ICT con contratti, due entità del registro DORA, otto rischi in fasi diverse (uno accettato, uno in accettazione) collegati ad applicazioni e fornitori |
| Incidenti | un incidente grave del fornitore cloud con classificazione e prima notifica inviata, uno chiuso, uno in gestione con azione correttiva, uno chiuso con postmortem |
| Change e rilasci | cinque change (standard, normale approvato dal CAB, con condizioni, di emergenza, in attesa del prossimo CAB) e sei rilasci su staging e produzione collegati ai change |
| Vulnerabilità | tre analisi con CVE pubbliche reali, due rilievi manuali di un test di penetrazione, due eccezioni (una approvata, una in attesa) |
| Conformità | quadri DORA e ISO 27001 (se non già importati), dieci controlli con requisiti, sei valutazioni di efficacia, evidenze valide, in scadenza e scadute, una verifica interna con richiesta, rilievo e piano d'azione |
| Valutazioni | questionari di sicurezza, DPIA e parere di conformità sulle richieste, portati a stati diversi |

### Cosa non fa

- Non crea applicazioni, né modifica la configurazione (integrazioni, provider AI, ruoli, processi): salvo `--enable-dora`.
- Non tocca i moduli spenti di serie (continuità/BIA, gestione dei test, discovery): se li accendi, i dati di quei moduli vanno aggiunti a parte.
- Non carica file: le evidenze sono note o raccolte automatiche.
- Non cancella nulla. Per ripartire da zero si azzera l'organizzazione, come è stato fatto.

### Limiti noti

Lo script è stato validato solo in sola lettura e con un server finto (percorsi, intestazioni, corpi JSON), non contro un'istanza vera. I corpi delle richieste sono stati ricavati dai gestori in `internal/api`; i valori configurabili per organizzazione (nomi delle fasi dei processi, campi personalizzati, tipi di valutazione, gruppi, categorie di costo) sono quelli del pacchetto di partenza: se l'istanza li ha cambiati, il passo interessato stampa una nota «ATTENZIONE» nel riepilogo e prosegue con il resto. Leggi sempre il riepilogo finale.
