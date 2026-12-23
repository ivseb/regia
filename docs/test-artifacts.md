# Prove, specifiche API e recupero delle pipeline

## Da una release alle CVE ancora presenti

1. Apri **Rilasci**, scegli una versione e apri **Prove per artefatto e verifiche API**. Lo stesso pannello è disponibile in **Configurazione → Collegamenti** se il servizio è già arrivato dal repository indicato e hai compilato la versione.
2. Confronta servizio, versione, digest e commit con la fonte. Regia usa la versione esatta. Se un’etichetta identifica più immagini, parti dalla scheda del rilascio con le impronte corrette.
3. **Ultime installazioni riuscite e CVE ancora aperte** mostra la versione effettivamente installata su ogni ambiente attivo del servizio. Controlla se ha sostituito quella selezionata. Aprendo una CVE si vedono anche gli altri servizi che ne sono interessati. Il pannello richiede le funzioni Rilasci e Inventario e i permessi di lettura.
4. Se manca la scansione o il digest non corrisponde, chiedi una nuova prova. La vista usa l'ultima scansione di ciascuna fonte per versione e digest. Mostra gli identificativi delle prime 25 CVE aperte per ambiente, comprese le deroghe, e il totale. Una scansione vecchia o con una data futura richiede una verifica.

## Quali prove sono disponibili

| Tipo | Provenienza | Significato |
| --- | --- | --- |
| Test e qualità | Riferimenti del collaudo, dello strumento di qualità o della CI | Esito dichiarato e data alla fonte |
| Sicurezza e distinta software | Report di vulnerabilità e SBOM ricevuti, oppure riferimenti esterni | La ricezione nativa attesta la presenza del documento. Per il rischio leggi le CVE |
| Installazione | Eventi di deploy o prova esterna | Esito per ambiente. Una prova esterna non modifica l’inventario |
| Specifica API | Simulazione in Regia | Sulla stessa specifica si distinguono progettazione, validazione e consegna |

**Registra prova esterna** richiede il riferimento originario, un codice o un URL HTTPS senza credenziali, parametri o frammenti. Compila gli identificativi leggendoli dalla fonte. Anche una piccola differenza di versione, digest o commit fa rifiutare l’associazione. Chi dispone di scrittura CI o dei diritti di sicurezza può registrare la prova. Le prove sono dichiarazioni tracciate. Il collegamento non certifica la fonte.

Regia considera l’ultima prova di ciascun tipo e fonte. Se la stessa etichetta è stata riutilizzata le prove con impronta diversa restano visibili e richiedono verifica. Lo storico mostra data, autore se presente, identificativo e riferimento. Per i risultati nativi sono riportati gli identificativi di origine o l’impronta SBOM. Oltre 500 prove il pannello segnala che il conteggio è parziale. Le prove non costituiscono un’autorizzazione al rilascio.

### Esempio di invio della CI

Invia un JSON a `POST /api/v1/devsecops/artifact-evidence` con il token di scrittura CI descritto nella [guida alle pipeline](pipeline-integration.md). Usa il valore `result.service_id` ricevuto da un evento reale e sostituisci gli identificativi di esempio. Le chiavi `source_*` provengono dal risultato da collegare. Per un rilascio noto, Regia controlla anche le impronte della pubblicazione.

```json
{
  "service": "00000000-0000-0000-0000-000000000001",
  "version": "1.2.3",
  "commit": "abc123",
  "digest": "",
  "kind": "test",
  "source": "QA",
  "reference": "TEST-124",
  "outcome": "passed",
  "observed_at": "2026-03-10T09:30:00Z",
  "source_version": "1.2.3",
  "source_commit": "abc123",
  "source_digest": ""
}
```

Per simulare due fonti aggiorna `kind` a `quality`, `source` a `CI` e `reference` a `QA-888`. Usa `passed`, `warning` o `failed`. Prova poi `source_version` pari a `1.2.4`. Il server risponde 422 e conserva il riepilogo precedente. L’API di lettura è `GET /api/v1/devsecops/artifact-evidence?service=<id>&version=<versione>`, con `digest` e `commit` facoltativi per disambiguare.

## Verifiche API

Apri **Verifica specifica API** come referente di architettura o sicurezza. Indica un riferimento riproducibile, la fase e la regola. Incolla OpenAPI 3 in JSON fino a 256 KiB, privo di segreti. La versione in `info.version` deve essere quella dell’artefatto. Regia conserva l’impronta SHA-256 del JSON normalizzato, l’esito e il riferimento. Conserva alla fonte la specifica originale.

| Fase | Controllo cumulativo |
| --- | --- |
| Progettazione | OpenAPI 3, almeno una operazione, percorsi con barra iniziale e identificativi operazione univoci |
| Validazione | Risposte per ogni operazione |
| Consegna | Con v2, anche un riepilogo per ogni operazione |

La regola v1 produce avvisi. La v2 segnala impedimenti simulati. Per una prova ripetibile scegli **Validazione**, **v2**, **Esempio senza risposte** e **Registra verifica**. Apri il risultato. Chi decide per la sicurezza può registrare una deroga con titolare attivo, motivazione e data futura. Il registro conserva l’attore e il permesso usato. All’istante di scadenza, o quando il titolare non è più attivo, la prova torna bloccante. La decisione resta consultabile.

Ripeti con **Esempio completo**. Cambiando specifica o versione della regola riparti dalle tre verifiche. Le verifiche precedenti e le loro deroghe restano nello storico. I controlli sono un insieme circoscritto di regole simulate, senza validazione completa dello standard OpenAPI, risoluzione di riferimenti esterni o modifiche ai gate operativi.

## Dopo la sospensione degli invii

Ridurre le viste di un gruppo lascia attive le pipeline. Disattivare il modulo DevSecOps interrompe gli invii e apre un intervallo di sospensione. Organizza il reinvio con i gestori delle fonti. Regia non interroga il sistema CI.

1. Prima della sospensione conserva l’elenco degli eventi alla fonte e stabilisci durata di conservazione e modalità di reinvio. Per i POST di pipeline con servizio e ricevuta usa `X-Regia-Source` e `X-Regia-Event-ID` stabili. L’identificativo deve essere univoco a parità di organizzazione, servizio, fonte e tipo di evento.
2. In assenza di ID il riferimento è SHA-256 del corpo JSON decompresso. Conserva gli stessi byte. La fonte predefinita è scanner, origine dell’evento o `pipeline`. I campi `scanned_at` e `at` datano l’evento. Se mancano, invia `X-Regia-Event-At` in RFC 3339, ad esempio `2026-03-10T09:30:00Z`. In presenza di una data nel corpo l’header deve essere coerente.
3. Dopo la riattivazione reinvia gli eventi originali. La risposta contiene `receipt.id`, `receipt.source`, `receipt.event_id`, l’istante della prima ricezione e il numero di invii. Un duplicato identico incrementa i tentativi senza creare una seconda ricevuta. Il riuso dello stesso ID con contenuto diverso viene rifiutato. Le semplici verifiche di collegamento non valgono come eventi.
4. In **DevSecOps → Dettagli tecnici → Vulnerabilità → Prepara → Confronta fonti e ricevute** indica per ciascuna fonte i giorni di conservazione, il tipo di reinvio e un ID atteso per riga. Regia confronta gli eventi dall’inizio della sospensione incluso fino alla ripresa esclusa, ricevuti per la prima volta dopo la ripresa. Controlla le differenze, reinvia quanto manca e aggiorna le ricevute.
5. Se l’assenza di eventi è confermata alla fonte, dichiarala esplicitamente. Verifica a parte fonti mai osservate, invii senza data, periodi precedenti al registro e connettori che non producono queste ricevute. Inserisci il riferimento della verifica esterna. Il server ricontrolla tutte le fonti e blocca la chiusura in caso di differenze o duplicati. In **Ultime 25 verifiche di recupero** resta la fotografia del confronto al momento della conferma.

Il controllo certifica la corrispondenza con l’elenco dichiarato e con le ricevute disponibili. L’eventuale completezza del registro esterno e gli eventi arrivati dopo la conferma restano da verificare alla fonte.
