# Iniziare dalle vulnerabilità

## Attivazione progressiva

1. In **Configurazione → Persone e accessi** crea il gruppo pilota. Identifica un responsabile della coda e un sostituto. Verifica prima gli incarichi con «Chi fa cosa» e poi l’accesso a un caso reale con «Vedi come». Il ruolo Sicurezza operativa è il punto di partenza per il triage.
2. In **Configurazione → Moduli** conserva DevSecOps acceso. In **DevSecOps → Vulnerabilità → Prepara → Perimetro operativo CVE** scegli «Gruppo pilota». Il profilo si applica al caricamento alle sole persone del gruppo che hanno già il diritto di leggere le vulnerabilità. Verifica prima in un gruppo ristretto, poi valuta «Tutti i lettori di CVE». L’amministratore conserva il menu completo.
3. In **Configurazione → Collegamenti delle pipeline** prepara una ricevuta. Per censire una prima esposizione servono dati effettivi. Una prova di connessione attesta che la pipeline raggiunge l’organizzazione. Un report attesta la scansione di una versione. L’installazione richiede un evento riferito alla stessa versione e all’ambiente.
4. In **Vulnerabilità → Prepara** controlla i servizi da associare. Il responsabile DevSecOps può assegnare un referente del censimento prima di collegare un servizio al catalogo. Il referente segue l’associazione senza ricevere altri permessi. Conserva la prima osservazione per la misura dei tempi.
5. Confronta la copertura degli ambienti, i casi critici e i lavori aperti. Se usi un ticket o un change esterno registra il riferimento nella campagna. Le 48 ore sono un confronto per il pilota. Il responsabile del processo deve validare la regola e le deroghe prima di usarle come misura aziendale.

### Effetti delle scelte

| Scelta | Effetto | Ritorno |
|---|---|---|
| Gruppo pilota | Menu dedicato, ricerca e comandi limitati. Il profilo parte con l’inventario. Seleziona le ulteriori funzioni da rendere accessibili. La ricezione continua. | Rimuovi la persona dal gruppo o ripristina il menu abituale. Verifica di nuovo i diritti ereditati. |
| Tutti i lettori di CVE | Stesso profilo dedicato per chi ha la lettura delle CVE, amministratori esclusi. | Seleziona «Nessuno» e applica. |
| DevSecOps disattivato | Le API del modulo rifiutano anche le consegne. Assegna prima i casi aperti, concorda un presidio esterno e conserva gli eventi a monte. | Riattiva il modulo, ripeti gli invii mancanti dalla fonte e registra la verifica per ogni intervallo. |

Il profilo facilita il lavoro. Per limitare l’accesso ai dati nei servizi comuni, nelle esportazioni, negli oggetti collegati e tramite integrazioni occorre verificare ruoli e perimetri. L’appartenenza al gruppo non aggiunge permessi. Le regole di notifica, i connettori e le automazioni già programmati per l’organizzazione vanno verificati separatamente. La scelta del profilo non li riprogramma.

### Personalizzare il menu

Per facilitare l’avvio di un gruppo, vai in **Configurazione → Persone e accessi → Gruppi**, apri il gruppo e scegli le aree in **Profilo di navigazione**. Salva il menu e ricarica la sessione del destinatario. Chi appartiene a più gruppi vede l’unione delle aree scelte, nei limiti del ruolo e dei moduli attivi. Per annullare la selezione scegli **Ripristina menu abituale** e salva.

Il profilo di navigazione regola il menu e la ricerca delle pagine. Un link diretto resta accessibile se il ruolo lo consente. Il perimetro operativo del pilota CVE limita anche le operazioni disponibili tramite API e prevale sulle preferenze di navigazione.

### Collegare una sorgente

- Predisponi un’identità tecnica con il permesso `devsecops.write` e un token con quel solo ambito. Configura `REGIA_TOKEN` nei segreti del sistema CI e `REGIA_URL` con l’origine pubblica di Regia, senza `/api/v1` e senza barra finale.
- Inserisci il percorso del repository e un nome stabile per ogni servizio, ad esempio `acquisti/api` con `ordini-api` e `ordini-worker`. Usa prove separate se i servizi hanno applicazioni, ambienti o versioni diverse. L’associazione al catalogo può attendere. Per il test di destinazione compila sia ambiente sia versione.
- Scarica il workflow manuale oppure esegui il file CLI con `sh regia.sh`. Il modello usa il contratto `regia.devsecops/v1`, il runner GitHub `ubuntu-24.04` e curl. Non richiede checkout, connettori, permessi di scrittura sul repository o un agente sul PC dell’utente.
- Aggiorna le ricevute. Controlla il log della CI se manca la risposta. La scheda mostra le prove recenti, distinte dall’ora di ricezione dei dati e dalla data del rapporto. Passa poi agli [esempi di invio](devsecops-api.md) e alla [guida della CLI](../ci/README.md).
- Dopo la riattivazione apri **DevSecOps → Vulnerabilità → Prepara → Confronta fonti e ricevute**. Indica per ciascuna fonte conservazione, modalità di reinvio e identificativi attesi. Verifica gli scostamenti prima di confermare. Il reinvio va eseguito alla fonte. Vedi [procedura e limiti del recupero](prove-artefatti.md#dopo-la-sospensione-degli-invii).

## Prove ripetibili

La CI esegue i test Go su PostgreSQL, i test web e gli scenari browser. Ogni esecuzione usa basi di collaudo separate. Per la prova di ritorno le organizzazioni di test sono create dallo scenario e vengono smaltite insieme al database temporaneo.

| Prova | Evidenza attesa |
|---|---|
| `TestProfiloCVEPilota` | Utenti dentro e fuori gruppo, nessun diritto nuovo, admin, cambio, prova autenticata, doppio invio, ordine inverso e riconciliazione |
| `TestVulnerabilitaCicloOperativo` | Due produzioni, collaudo, fonte assente, confine delle 48 ore, eccezione e rollback |
| `TestDemoAccessi` | Prima e seconda esecuzione coerenti, incarichi distinti e caso negativo isolato |
| `web/test/pipelineExample.test.ts` | CLI e corpo del passo GitHub mandano lo stesso contratto a un ricevitore su loopback |
| `web/e2e/setup/modular-adoption.spec.ts` | 24 viste, combinazioni, controllo della rete, prova da telefono, associazione tardiva ed entrata e uscita dal gruppo |
| `web/e2e/delivery/gate-releases-coverage.spec.ts` | Esiti diversi per destinazione, superamento del limite di 60 e ripetizione del lotto fallito |
| `web/e2e/access/impersonate-user.spec.ts` | Anteprima persistente, rifiuto delle scritture, ripristino dell’amministratore e diagnosi da entrambi i punti di ingresso |

Per verificare le quattro responsabilità della demo già popolata usa `scripts/demo-accessi.py` con `--coverage-only`. Senza `--apply` stampa soltanto la situazione. La prova completa con utenti, CAB e progetti sintetici è descritta nella [guida agli accessi](simula-utente.md).

## Aggiungere una funzione per volta

In **DevSecOps → Vulnerabilità → Prepara → Perimetro operativo CVE**, scegli gruppo o tutti i lettori. Attiva le funzioni desiderate e premi **Applica profilo**. La scelta vale per l’intero profilo. L’amministratore conserva i suoi accessi.

| Scelta | Cosa apre | Prova di ritorno |
|---|---|---|
| Inventario | Versioni installate e percorsi | Togli la spunta e controlla che resti la coda delle vulnerabilità |
| Rilasci | Piano, ambito e verifiche per versione | Verifica che il vecchio collegamento a Rilasci torni alla coda |
| Change | Calendario e gestione del cambiamento | Disattivare Change disattiva anche il CAB |
| Sedute CAB | Fascicolo e sedute | Attivare il CAB include Change. Il diritto di voto segue la composizione della seduta |
| Test di sicurezza | Incarichi e verifiche | Rimuovi la funzione e controlla la perdita di accesso per l’operatore pilota |
| Operazioni | Azioni operative | Controlla separatamente i diritti di esecuzione |

Il profilo limita le aree di lavoro delle persone selezionate. Restano in vigore ruoli, permessi, scadenze degli incarichi e interruttori di modulo. I flussi in ingresso e le elaborazioni di organizzazione possono continuare per gli altri utenti. Prima di fermare una sorgente o un modulo concorda con il titolare la conservazione e verifica il reinvio.
