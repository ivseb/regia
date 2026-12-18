# Connettore ALM/Quality Center (in sola lettura)

OpenText ALM/Quality Center è lo strumento dei test. Regia può restare a leggerlo, oppure sostituirlo **per gradi**:
1. **lettura:** Regia legge da ALM test set, istanze di test, esecuzioni e difetti, e li usa nella certificazione del rilascio, nel gate e nelle evidenze GRC (questa pagina);
2. **gestione dei test di Regia:** piano dei test, cicli, esecuzione e test automatici da JUnit ([guida](test-management.md));
3. **migrazione dello storico** da ALM: Test Plan, test set, esecuzioni con i passi, difetti, allegati come link ([guida](test-management.md#migrazione-da-alm-con-lo-storico)).

Quale fonte conta per certificazione, gate ed evidenze lo decide lo **strumento dei test**, per l'organizzazione e per ogni applicazione: ALM, Regia o entrambi ([guida](test-management.md#strumento-dei-test)).

Le tre fasi usano le stesse tabelle dei test, distinte da un'origine (`alm`, `native`, `import`). Il passaggio da ALM a Regia non cambia la certificazione, il gate o le evidenze.

**Regia non scrive mai su ALM:** niente test, esecuzioni, difetti o commenti. Le uniche chiamate che non sono letture aprono e chiudono la sessione.

Dove: **Configurazione → Integrazioni → ALM / Quality Center**. Serve il permesso «Amministrare l'organizzazione». La pagina ha quattro schede: **Integrazioni**, **Unità**, **Test set letti**, **Sincronizzazioni**.

## 1. Cosa legge, e cosa no

Per ogni progetto configurato (dominio e progetto):

| Collezione | Campi letti | Perché |
|---|---|---|
| `releases`, `release-cycles` | `id`, `name`, `parent-id`, il campo del numero di change se sta lì | nomi di release e ciclo, numero di change |
| `test-set-folders` | `id`, `name`, `parent-id` | cartella del test set, applicazione dalla cartella |
| `test-sets` | `id`, `name`, `parent-id`, `status`, `last-modified`, il campo del numero di change e quello dell'applicazione | il test set e il suo change |
| `test-instances` | `id`, `cycle-id`, `test-id`, `status`, `exec-date`, `exec-time`, `assign-rcyc`, `last-modified` | lo stato attuale di ogni test pianificato |
| `tests` | `id`, `name` | il nome del test (solo quelli che Regia non conosce) |
| `runs` | `id`, `name`, `cycle-id`, `testcycl-id`, `test-id`, `status`, `execution-date`, `execution-time`, `duration`, `last-modified` | lo storico delle esecuzioni |
| `defects` | `id`, `name`, `status`, `severity`, `detected-in-rel`, `detected-in-rcyc`, `last-modified` | i difetti aperti del change |
| `defect-links` | `first-endpoint-id`, `second-endpoint-id`, `second-endpoint-type` | a quale esecuzione, istanza o test set è legato un difetto |

- **Non legge:** passi delle esecuzioni, allegati, descrizioni, commenti, requisiti, Test Plan oltre al nome dei test.
- **Chi ha eseguito il test** (`owner` dell'esecuzione) è un dato personale: di default **non si legge**. Si conserva solo se chi configura attiva «Conserva il nome di chi ha eseguito i test». Se la si spegne, i nomi già letti si cancellano.

## 2. L'accesso ad ALM

Regia prova da sola il metodo giusto per la versione. La prova di connessione dice quale ha funzionato.

### API key (consigliata, da ALM 12.60)
1. In **Site Administration → API Key Management** crea una chiave per un utente di servizio. Danne una per ogni strumento.
2. Copia il **client id** e il **segreto**. Il segreto si vede solo alla creazione.
3. L'utente collegato alla chiave deve vedere i progetti in **sola lettura** (gruppo Viewer o equivalente).

Regia entra con `authentication-point/alm-authenticate`, usando il client id come utente e il segreto come password: è il metodo consigliato da ALM 15.00. Se ALM lo rifiuta (versioni da 12.60 a 14.x), riprova con `rest/oauth2/login`.

### Utente di servizio
Utente e password di un utente ALM, con sola lettura sui progetti. Regia entra con `authentication-point/alm-authenticate` (da ALM 12.00).

### Sessione e licenze
Dopo l'accesso Regia apre una sessione REST (`rest/site-session`) e la chiude alla fine di ogni lettura o prova. **Una sessione aperta occupa una licenza di ALM.** Per questo l'intervallo minimo è 10 minuti (predefinito 60).

Da ALM 16.00 le chiamate che non sono letture vogliono l'intestazione `X-XSRF-TOKEN`: Regia la manda sempre, se ALM ha dato il cookie.

## 3. Configurarlo in Regia

| Campo | Predefinito | Note |
|---|---|---|
| Indirizzo di ALM | — | quello di `qcbin`, per esempio `https://alm.azienda.it/qcbin`. Se manca, Regia aggiunge `/qcbin` |
| Accesso | API key (da ALM 12.60) | oppure **Utente di servizio e password**. I segreti sono cifrati e non tornano mai indietro: lasciati vuoti in modifica, restano quelli salvati |
| Progetti | — | uno o più, dominio e progetto **come in ALM** (maiuscole comprese), con **Aggiungi un progetto** |
| Numero di change → Dove sta | in un campo del test set, `user-01` | vedi §4 |
| Forma del numero (espressione regolare) | `[A-Za-z]{2,10}[0-9]{4,12}` | estrae il numero dal valore: «CHG0045120 - regressione» diventa `CHG0045120` |
| Come si riconosce l'applicazione | il progetto ALM | vedi §5 |
| Stati dei difetti chiusi | Closed, Rejected | gli altri stati contano come aperti. Cambiarli vale subito anche per i difetti già letti |
| Fuso orario del server ALM | Europe/Rome | le date di ALM non hanno fuso: sono nell'ora del server |
| Prima lettura (giorni indietro) | 90 | da 1 a 1095 |
| Intervallo (minuti, almeno 10) | 60 | da 10 minuti a 24 ore |
| Rete e certificati | spenti | come gli altri connettori (§8) |

Il nome dei campi utente (`user-01`, `user-template-03`…) si vede in ALM in **Customization → Project Entities**: è il nome del campo, non l'etichetta.

Poi, nel pannello dell'integrazione. In cima un elenco in cinque passi dice a che punto sei: credenziali, prova di connessione, unità scoperte, unità associate, prima sincronizzazione.
1. **Prova la connessione.** Regia entra, apre la sessione, legge qualche entità da ogni collezione di ogni progetto e chiude la sessione. Il messaggio dice con chi ha parlato: «Connessione riuscita con https://alm.azienda.it/qcbin con l'API key «regia-lettura». Progetti leggibili: 2.». Sotto, «Accesso riuscito con alm-authenticate» (oppure `oauth2/login`) dice quale metodo ha funzionato, e per ogni progetto c'è la tabella delle collezioni con l'esito e le entità viste.
2. **Unità → Leggi le unità da ALM**, poi conferma le proposte (§5).
3. **Sincronizzazioni → Sincronizza adesso**, oppure si aspetta il job periodico.

## 4. Dove sta il numero di change

Il numero di change collega i test al change di Regia, quindi a rilasci, richiesta, certificazione e gate. Il collegamento è **per numero o alias** del change (tabella `changes`), come per ServiceNow, e si fa alla lettura: resta giusto anche se il change di Regia nasce dopo.

| Scelta | Cosa succede |
|---|---|
| **Campo del test set** (predefinito) | ogni test set porta il numero in un suo campo, per esempio `user-01` |
| **Nome del test set** | il numero si cerca nel nome con l'espressione, per esempio «CHG0045120 regressione» |
| **Campo del ciclo** | tutti i test set del ciclo vanno al numero scritto nel ciclo. Il ciclo di un test set è quello delle sue istanze (`assign-rcyc`) |
| **Campo della release** | tutti i test set della release vanno al numero scritto nella release |

Se si cambia questa scelta, la lettura successiva riparte dalla finestra iniziale con la regola nuova.

## 5. Applicazioni

Regia propone a quale applicazione del catalogo corrisponde ogni **unità** ALM. Una persona conferma la proposta nella scheda **Unità**, come per i repository e i servizi CMDB.

| Scelta | Unità |
|---|---|
| **Progetto** (predefinita) | un progetto ALM = un'applicazione. Nel nome i trattini bassi valgono come spazi |
| **Cartella** | le cartelle di primo livello del Test Lab |
| **Campo del test set** | i valori di un campo (per esempio `user-02`) con il codice o il nome dell'applicazione |

I test set di un'unità non confermata si leggono lo stesso e compaiono nella certificazione, ma senza applicazione. Confermare, cambiare o togliere un'associazione aggiorna subito anche i test set già letti.

## 6. Quando legge

- Ogni intervallo, e con **Sincronizza adesso**. **Rileggi tutto** riparte dalla finestra iniziale.
- In modo incrementale: per ogni progetto e collezione un cursore su `last-modified`, salvato insieme ai dati. Il filtro è «dal cursore in poi»: le entità con la stessa ora si rileggono, senza doppioni.
- Un test set citato da istanze o esecuzioni recenti, ma modificato prima della finestra, si legge per id.
- Al massimo 5000 entità per collezione e progetto a ogni lettura; il resto alla successiva.

## 7. Effetti: certificazione, gate, evidenza

### Certificazione del rilascio
Nella sezione **Test** compare una riga per ogni test set del change, con origine **ALM**. Ogni riga dà:
- i test pianificati, superati, falliti, bloccati e non eseguiti, con il link ad ALM;
- l'applicazione (o il progetto), il ciclo o la release.

Sotto ci sono i **difetti aperti per gravità** collegati al change, con l'elenco. Un difetto è del change quando è legato a un test set del change, a una sua istanza o a una sua esecuzione. Con il numero sul ciclo o sulla release conta anche il ciclo o la release di rilevazione.

I numeri contano lo **stato attuale** di ogni test pianificato, cioè l'esito dell'ultima esecuzione. «Eseguiti» = superati + falliti + non completati. I non applicabili (N/A) non contano nella percentuale.

La gravità di ALM si normalizza così: «5-Urgent» è critica; «4-Very High» e «3-High» sono alte; «2-Medium» è media; «1-Low» è bassa. Si riconoscono anche le parole (bloccante, alta, media, bassa). Nella pagina resta anche il valore originale.

### Regola del gate «Test del change»
In **Configurazione → Gate di rilascio**, per ambiente:

| Parametro | Esempio | |
|---|---|---|
| Test falliti ammessi | 0 | |
| Test eseguiti, almeno (%) | 100 | sul totale senza i non applicabili |
| Conta i test bloccati | spenta | spenta = i bloccati non contano. Accesa, compare **Test bloccati ammessi** |
| Difetti aperti che contano | critici e alti | nessuno (i difetti non contano), critici, critici e alti, critici alti e medi, tutti |
| Difetti aperti ammessi | 0 | compare se i difetti contano |
| Senza esiti di test il gate non passa | sì | |

Contano i test set del change dell'applicazione del rilascio, più quelli senza applicazione: un change con più applicazioni non blocca un'applicazione per i test di un'altra.

### Evidenza GRC
Se nella sezione **Evidenze per la conformità** di **Configurazione → Gate di rilascio** un controllo è mappato sulla sorgente **Esito dei test del change, alla certificazione** (`tests`), generando la certificazione nasce anche un'evidenza «Esito dei test del change …» con i numeri. Il collettore è `devsecops.tests`.

## 8. Rete, proxy e certificati

Come per ServiceNow:
- **Rete interna:** un ALM nella rete aziendale vuole «Rete interna», che l'operatore deve consentire con `REGIA_CONNECTOR_ALLOW_PRIVATE`.
- **Proxy:** «Usa il proxy in uscita» passa dal proxy in uscita dell'operatore (`REGIA_CONNECTOR_PROXY`).
- **CA interna:** un certificato firmato dalla CA aziendale vuole la CA nel campo «Certificato della CA interna (PEM)».

Se davanti ad ALM c'è un accesso SSO che risponde con una pagina HTML, la prova di connessione lo dice: serve un percorso di `qcbin` raggiungibile senza SSO, o l'API key.

## 9. Provarlo

**Senza ALM:** `regia dev fake-alm` (binario di sviluppo: `make build-dev`) avvia un finto ALM con dati inventati, nel dominio `QUALITA` con i progetti `Ordini_online` e `Pagamenti`.
- Ci sono test set dei change `CHG0045120` e `CHG0045121`, un test fallito, uno bloccato, uno non eseguito e due difetti.
- Avvia Regia con `--dev`, che accetta `http://127.0.0.1`.
- Indirizzo `http://127.0.0.1:8191/qcbin`. API key: client id `regia-finto`, segreto `finto-segreto-sviluppo`. Oppure utente `regia.lettura`, password `finta-password-sviluppo`.
- Numero di change nel campo `user-01`. Applicazione dal progetto, dalla cartella di primo livello o dal campo `user-02`.
- `--legacy` simula ALM da 12.60 a 14.x, dove l'API key entra solo da `rest/oauth2/login`.

Per vedere la certificazione serve il change in Regia: lo crea un rilascio inviato dalla pipeline con quel numero di change.

## 10. Verificare che funzioni

1. **Prova la connessione** finisce con «Connessione riuscita…» e ogni collezione di ogni progetto è «leggibile». Un avviso «il campo … esiste ma è vuoto» dice che forse il numero di change sta in un altro campo (§4).
2. In **Unità** le unità delle tue applicazioni sono «associata».
3. In **Sincronizzazioni** l'ultima è «riuscita». La riga conta test set (quanti con un change), esecuzioni e difetti.
4. In **Test set letti** filtra per **Numero di change**: i numeri per stato devono coincidere con il Test Lab di ALM. **apri in ALM** porta al test set.
5. Nella certificazione del rilascio di quel change, sezione **Test**, compaiono le stesse righe con origine ALM.

Con le API (vedi [api.md](api.md)):
- `POST /api/v1/devsecops/alm/integrations/{id}/sync` avvia una sincronizzazione (`?full=true` rilegge tutto; serve `tenant.admin`);
- `GET /api/v1/devsecops/alm/integrations/{id}/runs` dà l'esito delle ultime;
- `GET /api/v1/devsecops/alm/test-sets?change=CHG0045120` dà i test set letti di un change (serve `element.read`).

La prova di connessione e le modifiche della configurazione vogliono una sessione: con un token API rispondono 403.

## 11. Errori tipici

| Messaggio | Che cosa fare |
|---|---|
| «ALM ha rifiutato l'API key» | client id o segreto sbagliati, chiave disattivata in **API Key Management**, oppure l'utente della chiave non vede i progetti |
| «ALM ha rifiutato utente o password (401)» | credenziali sbagliate o utente disattivato |
| «ALM ha autenticato l'utente ma non ha aperto la sessione» | di solito non c'è una licenza libera, o l'utente non ha accesso ai progetti. Riprova più tardi o allunga l'intervallo |
| «non trovato su ALM (404): controlla l'indirizzo» | l'indirizzo non arriva a `qcbin`. Su un proxy con un prefisso scrivi tutto il percorso, per esempio `https://qc.azienda.it/alm/qcbin` |
| «non trovato su ALM (404): «…». Controlla dominio e progetto» | dominio o progetto scritti diversamente da ALM: rispettano maiuscole e minuscole |
| «ALM ha negato la lettura di «…» (403)» | l'utente non ha accesso al progetto o al modulo (Test Lab, Defects…) |
| «ALM ha rifiutato la richiesta su «…» (400)» | di solito un campo che non esiste in quel progetto, per esempio il campo del numero di change o dell'applicazione |
| «risposta di ALM non leggibile … pagina HTML» | davanti ad ALM c'è un accesso SSO o un proxy: serve un percorso di `qcbin` raggiungibile senza SSO, o l'API key |
| «destinazione non consentita dalla protezione SSRF: indirizzo interno» | ALM è nella rete interna: l'operatore imposta `REGIA_CONNECTOR_ALLOW_PRIVATE=true` e tu spunti «Rete interna» |
| «certificato TLS non valido» | incolla la CA aziendale in **Certificato della CA interna (PEM)** |
| «nome host non risolto» oppure «ALM non ha risposto in tempo» | controlla l'indirizzo; se la rete esce solo dal proxy, spunta **Usa il proxy in uscita** |
| «fuso orario sconosciuto» | scrivi il fuso nella forma `Europe/Rome` |
| test set «senza change» in **Test set letti** | il numero non sta dove dice **Dove sta**, o non ha la **Forma del numero**: correggi e usa **Rileggi tutto** |

## 12. Permessi, audit e limiti

- **Permessi:**
  - integrazioni, unità, sincronizzazioni: `tenant.admin`, anche con un token API; le modifiche della configurazione solo con una sessione;
  - test set letti: chi legge le applicazioni (`element.read`).
- **Audit.** Ogni creazione, modifica, cancellazione, prova, scoperta, associazione e sincronizzazione è nel registro di audit (`devsecops.alm.*`), senza segreti.
- **Limiti:**
  - al massimo 5 integrazioni ALM per organizzazione e 50 progetti per integrazione;
  - 5000 entità per collezione e progetto a ogni lettura.
- **Link ad ALM:** sono nel formato `td://progetto.dominio.server/qcbin/…` che ALM copia con «Copia URL». Si aprono con il client di ALM o con ALM Client Launcher.
