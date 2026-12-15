# Simulare un utente

Chi amministra l’organizzazione può verificare le autorizzazioni di un’altra persona senza modificare i dati. Per controllare una singola richiesta, apri **Configurazione → Accesso a un oggetto**. Per controllare un solo profilo, apri **Configurazione → Persone**, scegli la persona e cerca la sezione **Accesso a un oggetto**.

Cerca l’elemento per titolo o chiave e premi **Verifica accessi**. Il risultato spiega chi può leggere la scheda, modificare titolo e testo, firmare un passo in attesa ed esportare il CSV dei requisiti. Mostra le fonti pertinenti, incluso il gruppo o l’incarico sul singolo elemento. Una firma per sostituzione riporta anche il titolare. Apri **Allegati, export e campi** sulla riga della persona per distinguere il caricamento dal download e per verificare le regole sui singoli campi personalizzati. Il controllo riguarda l’ultimo allegato disponibile e l’ultimo rapporto di avanzamento, anche quando è ancora in bozza. Per i progetti verifica l’esportazione della tracciabilità dei test. Per un rischio distingue la lettura del singolo elemento dall’esportazione del registro completo.

**Non applicabile** indica, per esempio, che manca un allegato da scaricare. Un campo nascosto dal modulo ha un’indicazione separata dal diritto di modifica manuale. Un campo calcolato segue il percorso di forzatura motivata. Ripeti la verifica dopo aver cambiato ruoli, appartenenze o fase del processo.

### Matrice di verifica

Le prove confrontano la diagnosi con la risposta del servizio usando la stessa identità. Per ricontrollare il comportamento dopo una modifica, usa un’organizzazione di prova.

| Ambito | Identità e variazione | Risultato da controllare |
| --- | --- | --- |
| Richiesta riservata | Lettore inserito tramite sottogruppo, poi rimosso e riammesso | Scheda, download e CSV requisiti perdono e riacquistano visibilità insieme. Il caricamento richiede il diritto specifico. |
| Campo con vincolo di fase | Responsabile Demand e amministratore | Il primo vede il blocco e la fase limite. L’amministratore può modificare. |
| Approvazione | Titolare, sostituto con delega valida o revocata | La diagnosi indica il titolare per cui firma il sostituto. La revoca interrompe quel potere. |
| Rapporto di avanzamento in bozza | PM e lettore | L’esportazione è riservata a chi può leggere la bozza. |
| Progetto | QA e referente privo di lettura | La matrice dei test e il relativo CSV seguono la stessa autorizzazione. |
| Rischio | Titolare del singolo rischio e lettore del registro | Solo il lettore dell’intero registro può esportare il CSV completo. |
| Test esterno | Due persone dello stesso fornitore | Solo la persona incaricata vede i materiali nel portale. Entrambe restano fuori dalle schede interne. |

Per provare una variazione di gruppo prima di effettuarla, usa [l’anteprima di identità aziendale](identita-aziendale.md#simulare-ingresso-trasferimento-e-uscita).

## Come si usa

1. In fondo al menu di sinistra, sopra il tuo nome, scegli **Simula un utente**. Lo vede solo chi amministra l'organizzazione.
2. Cerca la persona per nome, email, ruolo o team, oppure mostra solo un profilo, per esempio «Sicurezza operativa».
3. Per un controllo scegli **Vedi come · sola lettura**. Vedrai i comandi che la persona ha a disposizione. Le operazioni di scrittura sono bloccate dal servizio.
4. Per effettuare un’operazione scegli **Opera come …**. Le modifiche sono reali e tracciate. Se sei in anteprima, prima scegli **Torna …** e riapri la finestra.

La barra in basso indica sempre la modalità, il nome della persona e i suoi profili. **Cambia persona** è disponibile durante la simulazione operativa. **Torna …** chiude entrambe le modalità e ripristina i tuoi permessi. La scelta vale per la sessione del browser. Se usi più schede, ricaricale al cambio di identità.

Puoi aprire la stessa finestra anche dalla scheda di una persona in **Configurazione → Persone**, con **Vedi come o simula**.

## Collaudare il portale Business

Con dati fittizi, scegli un richiedente e verifica che ritrovi la sua richiesta, lo stato dopo la firma dello sponsor e l’eventuale collegamento al progetto. Confronta il risultato con i ruoli nella scheda della persona. Le azioni eseguite in simulazione operativa producono effetti reali. Per verificare la visibilità scegli **Vedi come · sola lettura**. Esci dalla simulazione e confronta [Chi fa cosa](chi-fa-cosa.md) con i permessi attesi. Il [tutorial di amministrazione](guide/11-amministrazione.md) mostra l’ingresso e il ritorno ad Admin.

## Che cosa dice la scheda

Per ogni persona, prima di entrare, leggi:

| Riga | Che cosa dice |
|---|---|
| Per Regia è | i profili che Regia le riconosce, gli stessi di «Da fare»: Project manager, Sicurezza operativa, Finanza… |
| Ruoli | i ruoli dell'organizzazione, e il gruppo da cui arrivano se non sono assegnati direttamente |
| Ruoli sugli oggetti | i ruoli che ha su richieste, progetti e altri elementi, con quanti elementi |
| Team, Gruppi, Organi, Unità organizzative | dove lavora e dove siede |
| Fornitore | per le persone di un fornitore |

Sotto il nome ci sono l'email, il tipo di accesso (membro, richiedente del portale, auditor, persona di un fornitore) e l'ultimo accesso. Puoi simulare ogni persona attiva che ha un accesso, anche un richiedente o una persona di un fornitore: vedrai il loro portale.

## Che cosa succede mentre simuli

- **In modalità operativa** permessi, visibilità, menu e «Da fare» sono quelli della persona scelta. Decisioni, commenti e passaggi di fase restano a suo nome.
- **Il registro di audit dice che eri tu.** L'avvio e la fine della simulazione sono eventi a tuo nome («Simulazione di un utente avviata», «conclusa»). Ogni azione fatta nel frattempo porta la nota **simulata da** con il tuo nome.
- **Vale solo in questa organizzazione.** Se la persona lavora anche in altre organizzazioni, non le vedi e non ci entri.
- **L'aspetto resta il tuo.** Tema e carattere sono i tuoi: lo schermo non cambia colore a ogni persona, e non cambi le preferenze dell'altra.

## Che cosa non puoi fare

L'identità della persona resta sua. Mentre simuli non puoi:

- creare o revocare i suoi token API;
- attivare, cambiare o togliere la sua verifica in due passaggi;
- collegare un'app a suo nome o revocare i suoi collegamenti;
- cambiare organizzazione.

Per farlo torna te stesso. Così la simulazione non lascia accessi che le sopravvivono.

La simulazione finisce da sola se la persona viene sospesa, se perdi il ruolo di amministratore o quando esci da Regia.

## Per chi integra

| Chiamata | Che cosa fa |
|---|---|
| `GET /api/v1/admin/impersonation/people` | le persone che si possono simulare, con profili, ruoli, gruppi, team e organi |
| `POST /api/v1/admin/impersonation` con `{"member_id": "…", "read_only": true}` | apre l’anteprima (`204`) |
| `POST /api/v1/admin/impersonation` con `{"member_id": "…", "read_only": false}` | apre la simulazione operativa (`204`), comportamento storico anche omettendo il flag |
| `DELETE /api/v1/admin/impersonation` | ripristina l’identità iniziale (`204`) |

La simulazione richiede la sessione del browser e il permesso di amministrare l’organizzazione. Con un token API risponde `403` (`auth.session_required`). Durante la simulazione `GET /api/v1/me` restituisce `impersonated_by` con l’identità di chi amministra e il flag `read_only`. In anteprima le operazioni di scrittura rispondono `403` (`impersonation.read_only`), salvo il termine dell’anteprima o la disconnessione. Durante la simulazione operativa le modifiche personali restano bloccate con `auth.impersonating`. Gli eventi di avvio e fine registrano la modalità. Le azioni eseguite in simulazione registrano anche il membro originario in `impersonated_by`.

Per la diagnosi usa `GET /api/v1/admin/object-access/{ref}`. Richiede `tenant.admin`. Specifica `member_id` per una persona o `q` per filtrare per nome ed email. Usa `offset` per scorrere i risultati, seguendo `page_size` e `more`. La risposta riguarda la visibilità e le operazioni correnti di ogni persona sull’elemento.

## Prova ripetibile

Lo script `scripts/demo-accessi.py` accede a un’organizzazione di prova e mostra profili mancanti, gruppi privi di membri diretti, copertura e quorum. Chiede la password senza mostrarla. Per evitare invii di email crea le identità solo quando la posta in uscita è disabilitata. Esegui lo script nel checkout di sviluppo con URL, slug e amministratore della demo.

```sh
python3 scripts/demo-accessi.py --url http://localhost:8080 --slug demo --admin admin@demo.test
```

Aggiungi `--apply` per creare le identità mancanti, i due progetti se il modulo è disponibile e un CAB di prova se manca. I profili hanno indirizzi riservati alla demo e si usano tramite **Simula un utente**. Il controllo segnala le assegnazioni inattese e conserva gli organi esistenti. Se esiste già un CAB, usa un suo componente effettivo per la prova. I moduli spenti rimangono spenti.

| Profilo di prova | Risultato atteso |
|---|---|
| Sara Fiori · PM | Gestisce il piano del progetto assegnato. Non può pianificare i rilasci. |
| Rita Verdi · Release | Gestisce rilasci senza l’incarico di PM. |
| Tommaso Sarti ed Elisa De Luca · CAB | Nel nuovo CAB sono i due votanti richiesti per il quorum. |
| Noemi Parisi · Richiedente | Entra nel portale del richiedente. |
| Paolo Locati · Cumulativo | Ha un progetto assegnato come Sara e in più il mandato sui rilasci di Rita. |
| Alessia Prati · BIA | Redige la BIA e prepara i test di continuità. |
| Gabriele Serio · Approvatore | Approva la BIA senza poterla redigere. |
| Viola Mori · Incidenti | Gestisce e classifica gli incidenti. |
| Matteo Lodi · Controlli | Gestisce i controlli e valida le evidenze. |

La prova automatica `TestDemoAccessi` crea un’organizzazione isolata, verifica il caso iniziale senza titolari e applica lo script due volte. `TestSostitutiPerAssenza` verifica la firma prima, durante e dopo una sostituzione. `TestRiservatezza` verifica anche un accesso ereditato da un sottogruppo e la sua revoca.
