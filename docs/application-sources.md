# Codice applicativo in Discovery

## Collegare un'applicazione

1. Un amministratore collega GitHub in Configurazione → Integrazioni e aggiorna l'elenco dei repository. In azienda è preferibile una GitHub App con lettura limitata ai repository interessati.
2. In Architettura apre la scheda dell'applicazione. Nella sezione Contesto sceglie **Collega repository GitHub**. La ricerca mostra fino a 30 repository disponibili per volta. Per restringere i risultati basta digitare parte del nome.
3. Per un repository già collegato sceglie **Configura**. Può impostare il ramo di analisi e autorizzare la lettura da parte di Discovery. Ogni salvataggio richiede una motivazione che viene registrata. Il ramo usato dalle pipeline rimane invariato.
4. In Discovery apre una ricerca personale e controlla i riferimenti mostrati nel contesto aziendale. L'invio al modello richiede il consenso.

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

Per codice applicativo e pipeline autorizzati tramite il catalogo, Discovery può leggere la struttura dei file YAML in `.github/workflows/`. Conserva i numeri di riga per la verifica sul commit. Al modello possono essere inviati, previa conferma, solo gli eventi, gli identificativi dei job e i riferimenti `uses` di questi file. L’analisi automatica di una versione applicativa privilegia il prodotto. Per una versione di libreria o infrastruttura selezionare esplicitamente il repository.

## Scegliere la revisione

| Situazione | Riferimento |
|---|---|
| Discovery e Vision | Ramo di analisi, oppure quello predefinito dal repository |
| Progetto | Chiave del progetto nel nome di un ramo aperto rilevato dal connettore |
| Incidente | Rilascio collegato al deploy corrente in produzione |
| CVE | Rilascio installato e ultima analisi della stessa versione che riporta la CVE |
| Rilascio | Versione e, se necessario, ambiente |
| Verifica puntuale | Scelta di un ramo oppure confronto del ramo del catalogo con un secondo ramo |

Le opzioni basate su pipeline richiedono dati del servizio collegato. Se i dati mancano o indicano commit diversi, selezionare un repository e precisare l'ambiente. Il confronto fornisce al modello evidenze delle due revisioni. Per una verifica esaustiva delle differenze occorre consultare il diff nel repository.

L'amministratore decide il consenso. Chi gestisce l'architettura e il responsabile del team proprietario possono cambiare il ramo dei repository collegati che sono autorizzati a vedere. Per ogni repository l'amministratore può delegare la lettura a singole persone o gruppi nella scheda dell'applicazione. La ricerca propone al massimo venti risultati alla volta. La delega richiede anche visibilità sull'applicazione e accesso alla Discovery. Le eccezioni fuori catalogo sono riservate agli amministratori. Togliere una persona da un gruppo le revoca la delega ricevuta tramite quel gruppo. Eventuali altre deleghe rimangono valide. Disattivare il consenso rimuove tutte le deleghe della sorgente. La bozza condivisa rielabora le sole fonti comuni. Per l'accesso straordinario a uno spazio privato valgono motivazione e registrazione.

## Verificare una risposta

In **Guidami** scrivi la domanda e apri **Contesto aziendale**. Controlla l'anteprima prima di autorizzare il modello. Se il perimetro cambia, verifica di nuovo i riferimenti. La lettura non aggiorna il catalogo o le regole aziendali.

- **Codice**. Ogni estratto riporta il file, la riga e il commit. Se la sorgente proviene dal catalogo autorizzato, l’anteprima e il modello ricevono anche il riferimento alla scheda dell’applicazione. Questo collegamento è indipendente dai dati di rilascio. Se la domanda riguarda un'applicazione diversa, l'unico repository disponibile non viene scelto per il solo fatto di essere l'unico.
- **Configurazione di Regia**. Per domande sulle scadenze CVE sono disponibili la matrice e i principali parametri effettivi. Le personalizzazioni hanno a fianco i valori iniziali del prodotto. Le domande sui rilasci possono includere un riepilogo di cinque controlli per ambiente al massimo, con il totale. Questi riscontri riguardano Regia nell'organizzazione corrente. Per le regole interne di altri prodotti servono evidenze specifiche.
- **Produzione**. Il confronto richiede il collegamento al servizio e un unico commit rilevato dalle pipeline. Le situazioni prive di un riferimento certo restano da verificare. Una coincidenza conferma la revisione segnalata dalla pipeline. Non dimostra lo stato del servizio né le opzioni attive nell'ambiente.

## Costi e copertura

Regia risolve il commit prima di leggere i file, controlla i permessi e confronta l'impronta delle evidenze con l'anteprima. Una variazione delle autorizzazioni o delle evidenze richiede una nuova anteprima.

La ricerca ordinaria segue al massimo due passaggi tra riferimenti e restituisce fino a tre estratti per repository, con un massimo di tre repository. L'approfondimento su un solo repository esamina fino a dodici file e fornisce al massimo sei estratti, entro 13.200 caratteri di codice. Il limite dei caratteri riguarda il codice. Interviste, altri dati aziendali, istruzioni e risposta incidono anch'essi sul costo del modello.

### Cosa resta dopo l'analisi

Il codice rimane nel repository. La ricerca legge su richiesta alcuni file del commit autorizzato. Gli estratti sono visibili nell'anteprima e, dopo il consenso, entrano nella richiesta al fornitore AI. Per il trattamento esterno si applicano le condizioni del fornitore. Il database conserva la configurazione, le deleghe e gli eventi di accesso. I file e gli estratti letti dal connettore restano fuori dal database. Le fonti caricate manualmente, le loro sintesi e i contenuti che si decide di salvare seguono le normali regole di Discovery.

Per riusare i risultati tra riavvii, Regia conserva sotto `cache/discovery` nella cartella dati solo impronte numeriche cifrate dei simboli già osservati, con pesi e scadenza. La corrispondenza richiede la stessa organizzazione, lo stesso collegamento, la stessa revisione della delega e lo stesso file Git. Il confronto per similarità del coseno è locale e non richiede chiamate AI. I file suggeriti dall'indice sono riletti al commit scelto. Le parole originali, i nomi dei file e le domande sono esclusi dal formato su disco.

- Ogni istanza ha un limite complessivo di 2.048 impronte di file, 256 simboli per file e 8 MiB per i file definitivi. I dati scadono dopo 24 ore. La rimozione avviene al ciclo di pulizia successivo o al riavvio.
- Usare una cartella dati dedicata all'istanza. La cache è ricostruibile e si può escludere dai backup. Una partizione danneggiata viene ignorata.
- Per lavorare solo in memoria impostare `REGIA_DISCOVERY_INDEX=false` e riavviare. Se si vuole eliminare anche il contenuto preesistente, a servizio fermo rimuovere soltanto i file `symbols-v1-*.bin` e i relativi temporanei da `cache/discovery`.

Una ricerca parziale può omettere implementazioni, codice generato e dipendenze esterne. Per un dubbio su un file specifico si può indicarne il percorso con la ricerca manuale. Un comportamento osservato nel codice non dimostra che l'organizzazione abbia approvato o attivato la regola.

## Controllare la qualità

La prova automatica `TestDiscoveryEvidenceAcrossApplications` verifica quattro regole in linguaggi diversi e un caso senza riscontri, su alberi piccoli e con 5.000 percorsi estranei. Controlla commit, file, riga, contenuto, assenza di falsi riscontri e budget di lettura. Misura il recupero delle fonti. La qualità della risposta generata richiede anche una prova con il modello scelto.

Per ripetere il collaudo con un modello reale, usare dati dimostrativi e registrare versione, domanda, risposta attesa, fonti, costo e latenza. Verificare almeno una soglia inclusiva, un'eccezione che prevale sulla soglia, una configurazione diversa dai valori iniziali e una domanda senza fonti. Ripetere dopo una revoca e dopo un cambio del ramo. Una citazione deve supportare l'affermazione e rimandare alla versione esaminata. Annotare come errore qualunque conferma di un deploy priva di evidenza corrispondente.
