# Codice applicativo in Discovery

## Collegare un'applicazione

1. Un amministratore collega GitHub in Configurazione → Integrazioni e aggiorna l'elenco dei repository. In azienda è preferibile una GitHub App con lettura limitata ai repository interessati.
2. In Architettura apre la scheda dell'applicazione. Nella sezione Contesto sceglie **Collega repository GitHub**. La ricerca mostra fino a 30 repository disponibili per volta. Per restringere i risultati basta digitare parte del nome.
3. Per un repository già collegato sceglie **Configura**. Può impostare il ramo di analisi e autorizzare la lettura da parte di Discovery. Ogni salvataggio richiede una motivazione che viene registrata. Il ramo usato dalle pipeline rimane invariato.
4. In Discovery apre una ricerca personale e controlla i riferimenti mostrati nel contesto aziendale. L'invio al modello richiede il consenso.

Per una dimostrazione con un progetto aperto è disponibile anche l'URL pubblico GitHub in sola lettura. Usa la quota anonima. La selezione di un repository pubblico non assegna credenziali e non avvia sincronizzazioni. Un errore di autenticazione su un collegamento aziendale interrompe la lettura di quella fonte.

Il collegamento ammette più repository per applicazione. Un repository confermato rimane assegnato alla sua applicazione. Per riassegnarlo si usa la configurazione del connettore. La riassegnazione azzera il ramo di analisi e il consenso specifico del catalogo. La configurazione Discovery conserva le eccezioni fuori catalogo. Quando l'amministratore salva l'associazione, Regia rimuove la relativa eccezione con lo stesso nome.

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

L'amministratore decide il consenso. Chi gestisce l'architettura e il responsabile del team proprietario possono cambiare il ramo dei repository collegati che sono autorizzati a vedere. Solo gli amministratori che hanno accesso alla Discovery possono usare il codice nelle analisi personali. La bozza condivisa rielabora le sole fonti comuni. Per l'accesso straordinario a uno spazio privato valgono motivazione e registrazione.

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
