# Test di sicurezza pianificati

Un pentest, un DAST, una revisione del codice o un audit di sicurezza sono lavori che si chiedono, si preparano, si fanno e si chiudono. Regia li segue come qualunque altro lavoro e fa una cosa in più: quando un test finisce bene, **chiude in una volta i requisiti di sicurezza che quel test copre**, invece di farti verificare le celle una per una. I rilievi del rapporto diventano vulnerabilità come le altre, con la loro scadenza e i loro responsabili.

Serve a chi gestisce la sicurezza applicativa, a chi risponde di un'applicazione e a chi deve dimostrare, in una verifica, quando un'applicazione è stata provata l'ultima volta.

## Il percorso di un test

Il test ha una chiave propria (PT-1, PT-2…) e passa da queste fasi:

1. **Richiesto.** Hai deciso cosa provare: tipo di test, applicazioni, versione, perimetro, fornitore, finestra.
2. **In preparazione.** Compare la lista di preparazione, con le voci che il fornitore aspetta da te (indirizzi, utenze di prova, autorizzazione firmata…). Ogni voce ha una scadenza, calcolata dall'inizio della finestra.
3. **Pianificato.** Finestra e fornitore sono confermati.
4. **In esecuzione.** Non si entra se resta anche una sola voce della lista aperta: è il controllo che evita di far partire un test senza utenze o senza autorizzazione. Chi amministra l'organizzazione può passare lo stesso, scrivendo il perché; resta nel registro.
5. **Concluso.** Si registra l'esito (superato, superato con rilievi, non superato) e il link al rapporto. Senza esito non si conclude.

Un test si può **annullare** (con una motivazione) e **riaprire**.

Le fasi si possono rinominare in Configurazione → Processi come ogni altro processo; i controlli restano.

## Chi fa cosa

- **Responsabile del test:** chi lo chiede ne è il responsabile, e può cambiarlo. Segue la preparazione e, a test concluso, può chiudere i requisiti.
- **Esecutore:** chi lavora al test dalla parte di chi lo esegue.
- Registrare i rilievi serve il permesso sulle vulnerabilità (chi fa sicurezza); chiedere o modificare un test, quello di scrittura. Chi amministra l'organizzazione può tutto, sempre.

## Incarichi esterni

Per affidare un controllo a una persona esterna servono un test aperto e un change accessibile con almeno un’applicazione in comune. Chi gestisce i fornitori invita il destinatario in **Configurazione → Fornitori e affidamenti**. La persona attiva il proprio account e il secondo fattore.

Il passaggio al profilo fornitore richiede una nuova autenticazione per le sessioni senza prova del secondo fattore. Con OIDC il gestore deve attestare `mfa` nella lista `amr` del token di identità firmato. Il portale accetta solo token personali emessi da una sessione con secondo fattore. I token precedenti senza prova vanno sostituiti anche se in seguito si è attivato il secondo fattore.

1. Chi gestisce la sicurezza o amministra l’organizzazione apre il test e seleziona **Incarichi esterni → Affida il test a una persona**.
2. Seleziona destinatario e change. Indica la scadenza in ora locale, entro 366 giorni, il perimetro e gli eventuali estratti testuali autorizzati. Verifica i contenuti prima di confermare. Escludi credenziali, segreti e dati personali superflui.
3. Nel portale **I miei test di sicurezza** il destinatario seleziona **Prendi in carico**. Con **Consegna rapporto** e la conferma finale invia un testo che resta invariato. Un collega della stessa società non vede l’incarico.
4. Sul test, il responsabile interno legge il rapporto. **Approva rapporto** lo collega al change con autore dell’approvazione e data. Può approvarlo anche dopo la scadenza se la consegna era avvenuta in tempo. Per richiedere una nuova versione revoca l’incarico ancora in attesa di approvazione e creane uno nuovo.
5. Sul change, chi ha il permesso di sicurezza e legge entrambi gli elementi ritrova il documento in **Rapporti di sicurezza approvati**. Il rapporto è un’evidenza. L’esito del test e la decisione sul change restano espliciti.

L’incarico concede soltanto il perimetro, i materiali riportati e il proprio rapporto. Non apre la scheda del test, gli allegati interni, il change o le vulnerabilità. Eventuali affidamenti applicativi separati restano indipendenti. Il servizio verifica a ogni apertura e operazione il destinatario, la scadenza, lo stato degli elementi e il collegamento applicativo. **Revoca incarico** chiude l’accesso. Alla scadenza, all’approvazione o alla conclusione del test il portale smette di mostrare quei contenuti. Il registro traccia conferimento, presa in carico, consegna, approvazione e revoca senza riportare i testi condivisi.

## I rilievi

Dal test, nella fase «In esecuzione» o «Concluso», si registrano più rilievi in una volta. Per ognuno: titolo, gravità, descrizione e, se serve, l'applicazione (quando il test ne prova più d'una). Regia dà un riferimento (per esempio PT-2026-14-F01, dal codice del fornitore) e crea le vulnerabilità, con scadenza dalla politica dell'organizzazione e responsabile secondo il team dell'applicazione.

Per ogni rilievo puoi indicare i **requisiti che smentisce**. Finché il rilievo è aperto, quei requisiti non si chiudono con la verifica in blocco.

Nota: il controllo «Vulnerabilità» del gate di rilascio conta le CVE che arrivano dalle scansioni dei servizi; i rilievi di un test non hanno servizio né versione, quindi quel controllo non li vede. Li conta il controllo «Test di sicurezza fatto».

## Chiudere i requisiti in blocco

Con il test concluso e non «non superato», dalla scheda del test: **Verifica dei requisiti coperti**.

1. Scegli i metodi di verifica dei requisiti da chiudere (di solito quello del tipo di test: i requisiti «da pentest» con un pentest, quelli «da audit» con un audit).
2. **Anteprima.** Non scrive niente. Dice, per esempio: «Chiude 214 requisiti su CRM-CLI e POL-CORE; 3 restano aperti per il rilievo F01». Elenca anche i requisiti lasciati fuori e perché.
3. **Verifica.** Ogni requisito chiuso riceve una verifica firmata, con il test come evidenza.

Restano aperti:
- i requisiti smentiti da un rilievo ancora aperto, sulla stessa applicazione;
- quelli per cui chi verifica non può farlo: non è né responsabile del test né verificatore del requisito, oppure ha realizzato lui stesso la cella (**separazione dei compiti**: chi costruisce non verifica);
- quelli che hai escluso a mano.

Chi amministra l'organizzazione può verificare anche in questi casi, d'ufficio e con la motivazione.

La verifica è una sola operazione nel registro, con i conteggi. Ripeterla non cambia niente di ciò che è già chiuso.

### Altre azioni in blocco sui requisiti

Nella matrice dei requisiti di una richiesta ci sono due azioni per chi ha molti requisiti da trattare:

- **Accetta tutti:** accetta i requisiti proposti di cui sei responsabile.
- **Segna come realizzati:** passa a «da verificare» le celle aperte che hai realizzato.

Entrambe hanno l'anteprima, si possono restringere a un'applicazione e dicono cosa lasciano fuori e perché.

## Il controllo del gate «Test di sicurezza fatto»

Nelle regole di un ambiente (Configurazione → Gate di rilascio) si può aggiungere la regola **Test di sicurezza fatto**: il rilascio passa se l'applicazione ha un test concluso del tipo richiesto, non «non superato», non più vecchio del limite e senza rilievi aperti delle gravità che bloccano.

Opzioni:
- **Tipi di test:** di solito solo il pentest.
- **Quando:** una condizione sui dati dell'applicazione, per chiedere il test solo dove serve.
- **Età massima:** in giorni; zero vuol dire quanto stabilito dalla cadenza per la criticità dell'applicazione.
- **Gravità che bloccano:** di solito critica e alta.

I motivi sono scritti per chi non è tecnico: «Nessun pentest concluso per CRM-CLI negli ultimi 12 mesi», «Il pentest PT-2026-14 ha 1 rilievo alto aperto».

## Scadenze e cadenza

In Configurazione → Test di sicurezza decidi **ogni quanti mesi** si rifà un test, per tipo e per criticità dell'applicazione (per esempio un pentest ogni 12 mesi per le applicazioni critiche). In Devsecops → Test di sicurezza trovi l'elenco delle scadenze: **scaduto**, **in scadenza**, **mai fatto** o **in regola**, con il pulsante **Prenota**, che crea già il test in «Richiesto».

Ogni giorno Regia controlla le scadenze e **avvisa una volta sola** per scadenza il responsabile del team dell'applicazione e chi segue la sicurezza. Il preavviso (30 giorni di partenza) si regola, come i giorni prima dell'inizio della finestra entro cui chiudere la lista.

La stessa pagina di configurazione tiene la **lista di preparazione di partenza** per tipo di test.

## Dopo l'aggiornamento

Il modulo fa parte del DevSecOps. Nelle organizzazioni nuove è già pronto; in quelle esistenti basta `regia tenant provision --slug <organizzazione>`, o chiedere a chi amministra di aprire Configurazione → Test di sicurezza.
