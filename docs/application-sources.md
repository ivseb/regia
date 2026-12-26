# Codice applicativo in Discovery

## Collegare un'applicazione

1. Un amministratore collega GitHub in Configurazione → Integrazioni e aggiorna l'elenco dei repository. In azienda è preferibile una GitHub App con lettura limitata ai repository interessati.
2. In Architettura apre la scheda dell'applicazione. Nella sezione Contesto sceglie **Collega repository GitHub**. La ricerca mostra fino a 30 repository disponibili per volta. Per restringere i risultati basta digitare parte del nome.
3. Per un repository già collegato sceglie **Configura**. Può impostare il ramo di analisi e autorizzare la lettura da parte di Discovery. Ogni salvataggio richiede una motivazione che viene registrata. Il ramo usato dalle pipeline rimane invariato.
4. In Discovery apre un argomento e sceglie **Cerca nel codice**. L'invio al modello richiede il consenso.

Per una dimostrazione con un progetto aperto è disponibile anche l'URL pubblico GitHub in sola lettura. Usa la quota anonima. La selezione di un repository pubblico non assegna credenziali e non avvia sincronizzazioni. Un errore di autenticazione su un collegamento aziendale interrompe la lettura di quella fonte.

Il collegamento ammette più repository per applicazione. Un repository confermato rimane assegnato alla sua applicazione. Per riassegnarlo si usa la configurazione del connettore. La riassegnazione azzera il ramo di analisi e il consenso specifico del catalogo. La configurazione Discovery conserva le eccezioni fuori catalogo. Quando l'amministratore salva l'associazione, Regia rimuove la relativa eccezione con lo stesso nome.

## Scegliere il ruolo in Architettura

Per un repository collegato tramite GitHub, l’amministratore sceglie il ruolo durante l’associazione o dalla scheda dell’applicazione, in **Dettagli → Contesto → Configura**. Il ruolo e l’autorizzazione alla lettura in Discovery sono indipendenti. I collegamenti esistenti conservano il comportamento iniziale di codice applicativo finché non vengono riclassificati.

| Ruolo | Versioni | Deploy applicativi | Controlli del connettore |
|---|---|---|---|
| Codice applicativo | Rilasci dell’applicazione | Sì | Attivi |
| Pipeline CI/CD | Nessuna | No | Attivi |
| Libreria condivisa | Proprie del componente | No | Attivi |
| Infrastruttura come codice | Proprie del componente | No | Attivi |
| Documentazione | Nessuna | No | Facoltativi |

**Esempio.** Per un portale e i suoi workflow riusabili, scegliere *Codice applicativo* per il portale e *Pipeline CI/CD* per i workflow. Un tag dei workflow non pubblica una nuova versione del portale. Se il workflow invia un evento per il portale deve indicare come servizio il portale. In Configurazione → Integrazioni → GitHub → Repository il conteggio dei tag senza Release è disponibile solo per i ruoli con versioni. Il profilo conserva la scelta anche quando il ruolo la rende inattiva. Una versione pubblicata senza ambiente non prova che sia installata.

La nuova classificazione si applica anche alle viste dei rilasci applicativi. Lo storico del servizio rimane consultabile. La sincronizzazione successiva rilegge i dati del repository interessato. I report di sicurezza e le distinte dei componenti allegati alle Release restano acquisibili anche per le pipeline se il profilo li prevede.

La ricerca nel codice legge i repository autorizzati di ogni ruolo. La versione in produzione è disponibile solo per il codice applicativo.

## Scegliere la revisione

| Scelta | Riferimento |
|---|---|
| Versione di adesso | Ramo di analisi, oppure quello predefinito dal repository |
| Versione in produzione | Commit del rilascio in produzione rilevato dalle pipeline |

L'amministratore decide il consenso. Chi gestisce l'architettura e il responsabile del team proprietario possono cambiare il ramo dei repository collegati che sono autorizzati a vedere. Per ogni repository l'amministratore può delegare la lettura a singole persone o gruppi nella scheda dell'applicazione. La ricerca propone al massimo venti risultati alla volta. La delega richiede anche visibilità sull'applicazione e accesso alla Discovery. Le eccezioni fuori catalogo sono riservate agli amministratori. Togliere una persona da un gruppo le revoca la delega ricevuta tramite quel gruppo. Eventuali altre deleghe rimangono valide. Disattivare il consenso rimuove tutte le deleghe della sorgente. Per l'accesso straordinario a uno spazio privato valgono motivazione e registrazione.

## Verificare una risposta

Una ricerca si chiede dalla scheda di un argomento, con **Cerca nel codice**, o dalla chat della Discovery. La può chiedere chi modifica la Discovery e può far leggere almeno un repository. Il consenso si dà a ogni domanda.

- **Prove**. Ogni prova riporta file, riga e commit e apre la riga su GitHub. Regia scarta le prove che non corrispondono a un file e a una riga letti davvero.
- **Dubbi**. La risposta elenca che cosa non è sicuro. Una ricerca può omettere codice generato, dipendenze esterne e configurazioni dell'ambiente.
- **Produzione**. Serve un'unica versione rilevata dalle pipeline. In mancanza di un riferimento certo Regia si ferma e lo dice. Una coincidenza conferma la revisione segnalata dalla pipeline, non lo stato del servizio.
- **Chi la vede**. La risposta, con i nomi dei file, diventa una fonte comune della Discovery: la legge anche chi non ha accesso al repository. Il codice no.

## Più applicazioni insieme

**Guarda dove tocca**, nel quadro della Discovery, controlla una per una le applicazioni collegate in Architettura, al massimo venti e due repository per applicazione ([guida](guide/13-discovery.md#dove-tocca-questo-lavoro)). Alla fine confronta i nomi di code ed eventi con quelli di altre quaranta applicazioni al massimo, senza mandarne il codice all'AI, per accorgersi dei collegamenti che in Architettura mancano.

In una prova con tredici applicazioni inventate e un modello sul computer di casa, le dodici collegate sono state percorse in circa due minuti e le otto da cambiare trovate tutte, due volte su due. Tolto un collegamento da Architettura ne ha trovate quattro, ma ha detto che l'elenco era incompleto e quale collegamento mancava.

## File di configurazione

Dai file di configurazione (YAML, XML, JSON, properties, script e simili) escono solo i nomi di code ed eventi, i percorsi, gli indirizzi e i valori ammessi. Il resto viene tolto prima di arrivare all'AI, e una riga che parla di password, gettoni o chiavi si toglie tutta. Dei file CSV si leggono solo le tabelle che traducono codici in altri codici.

## Che cosa non dice

Un comportamento osservato nel codice non dimostra che l'organizzazione abbia approvato o attivato la regola.

## Costi e copertura

Regia risolve il commit, scarica in memoria i file di testo del repository a quel commit (al massimo tre repository per domanda) e dà al modello strumenti di sola lettura per cercare e aprire i file, in non più di nove giri. Se la domanda non nomina un repository e quelli possibili sono di più, sceglie per pertinenza oppure chiede di indicarlo. I permessi sono ricontrollati alla fine: se nel frattempo sono stati tolti, la risposta non viene salvata.

Una domanda su un repository medio dura uno o due minuti e nelle misure con `gemini-4-carbon` è costata fra 0,28 e 0,45 dollari. Oltre 0,80 dollari l'indagine deve concludere con ciò che ha già letto. Valgono anche il limite mensile della Discovery e quello dell'organizzazione. Le ricerche si fanno una alla volta; in ogni Discovery ne possono attendere cinque.

### Cosa resta dopo la ricerca

Il codice rimane nel repository. Regia lo tiene in memoria per il tempo della ricerca e manda al fornitore AI solo le parti che il modello apre. Nel database restano la domanda, la risposta, i riferimenti a file e righe, il costo e gli eventi di accesso. Per il trattamento esterno si applicano le condizioni del fornitore.

## Controllare la qualità

`internal/itest/discovery_lookup_test.go` prova permessi, versioni, errori e salvataggio con un GitHub e un modello simulati. La qualità della risposta richiede una prova con il modello scelto.

Per il collaudo usare dati dimostrativi e registrare versione, domanda, risposta attesa, prove, costo e durata. Verificare almeno una funzione che c'è, una che c'è in parte, una che manca e un caso simile che non è la stessa cosa. Ripetere dopo una revoca e dopo un cambio del ramo. Ogni prova deve sostenere l'affermazione e rimandare alla versione esaminata.
