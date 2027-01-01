# Avvisi sul computer e sul telefono

Regia può avvisarti come fanno le altre applicazioni: un avviso del sistema, anche mentre stai facendo altro. Questa guida è per chi li riceve e, nella seconda parte, per chi amministra Regia e la rete.

## Attivarli

1. Apri il tuo **Profilo**, sezione **Notifiche**.
2. Premi **Attiva su questo dispositivo** e rispondi **Consenti** alla domanda del browser.
3. Premi **Prova**: deve comparire un avviso.

Vale per il browser che stai usando. Su un altro computer o sul telefono si attiva di nuovo da lì.

Su **iPhone e iPad** prima installa Regia (il **Profilo** ti dice che cosa toccare), aprila dalla sua icona e poi attiva gli avvisi.

## Che cosa arriva

In partenza solo ciò che **aspetta te**: firme, valutazioni, scadenze, domande, citazioni. Nella tabella sotto, la colonna **Sul dispositivo** accende o spegne ogni gruppo, o il singolo avviso.

- L'avviso dice che cosa ti aspetta, mai su quale richiesta: si legge anche a schermo bloccato.
- Se lo premi, Regia si apre nel punto giusto.
- Se stai già guardando Regia non compare: la novità è lì davanti.
- Se ne arrivano più di tre insieme mentre Regia è chiusa, un avviso solo li conta.

## Spegnerli

**Spegni qui** li toglie dal dispositivo che stai usando. Sotto, in **Altri dispositivi**, togli quelli che non usi più. Per ricevere di nuovo gli avvisi su un dispositivo rimosso, apri il profilo su quel dispositivo e premi **Attiva su questo dispositivo**. Se esci da Regia con **Esci** si spengono da soli: su un computer in comune chi entra dopo non vede i tuoi.

## Con Regia aperta o anche chiusa

| | Con Regia aperta | Anche a Regia chiusa |
|---|---|---|
| Quando arrivano | la finestra è ridotta a icona o in un'altra scheda | sul telefono sempre, sul computer finché il browser è in funzione |
| Che cosa serve | niente | chi amministra li accende, e la rete lo permette |
| Da dove passano | solo dal server di Regia | dal servizio di chi fa il browser |

Il browser può mettere a riposo una scheda ferma da molto: se conti sugli avvisi per tutto il giorno, meglio averli anche a Regia chiusa.

---

# Per chi amministra

In **Configurazione → Avvisi dell'organizzazione**, sezione **Avvisi sui dispositivi**, premi **Accendi anche a Regia chiusa**. In partenza è spento. Chi aveva già attivato gli avvisi non deve fare altro: il suo dispositivo si collega alla prima apertura di Regia. La scelta resta nel registro.

Non costa niente e non serve nessun account presso Google, Microsoft, Apple o Mozilla.

## Che cosa esce dalla rete

Un browser chiuso lo può svegliare solo il servizio di chi lo produce. Il server di Regia consegna lì l'avviso, e il servizio lo porta al dispositivo.

- Il testo parte **cifrato per il solo dispositivo che lo riceve**: il servizio non può leggerlo.
- Il servizio vede l'indirizzo tecnico del dispositivo, l'ora, la dimensione e l'indirizzo pubblico di Regia (`REGIA_BASE_URL`).
- Il testo è generico, senza titoli, codici o nomi.

## Regia nella rete interna

Funziona anche se da Internet Regia non si raggiunge: è il server che chiama fuori, mai il contrario. Servono due strade, tutte in uscita.

**Dal server di Regia**, porta 443:

| Browser | Dominio |
|---|---|
| Chrome, e gli altri browser su Android | `fcm.googleapis.com` |
| Edge | `*.notify.windows.com` |
| Safari, iPhone e iPad | `*.push.apple.com` |
| Firefox | `*.push.services.mozilla.com` |

Bastano quelli dei browser che usate. **Prova la rete** dice quali si raggiungono e quale dominio aprire. Se in uscita c'è un proxy, vale `REGIA_CONNECTOR_PROXY`.

**Dai computer e dai telefoni**, verso il servizio del loro browser:

| Browser | Dominio e porte |
|---|---|
| Chrome e Android | `mtalk.google.com`, porte 5228-5230 o 443 |
| Edge | `*.wns.windows.com`, porta 443 |
| Safari, iPhone e iPad | `*.push.apple.com`, porta 5223 o 443 |
| Firefox | `push.services.mozilla.com`, porta 443 |

I telefoni che usano la rete mobile hanno già la strada aperta. I servizi di Microsoft possono non funzionare attraverso un proxy che ispeziona il traffico: in quel caso il dominio va escluso.

Regia si raggiunge in `https`: senza, il browser non permette né gli avvisi né l'installazione.

## Se non arrivano

| Che cosa si vede | Che cosa fare |
|---|---|
| Nel profilo: «Per ora arrivano solo con Regia aperta» | La prima volta può volerci un minuto. Se resta così, il computer non raggiunge il servizio del suo browser: controlla la seconda tabella |
| Con **Prova**: «Il server di Regia non raggiunge il servizio» | Apri dal server il dominio della prima tabella |
| Con **Prova**: «Avviso inviato», ma non si vede | Il computer o il telefono non mostra gli avvisi del browser: controlla le sue impostazioni e la modalità «non disturbare» |
| «Il browser blocca gli avvisi di Regia» | La persona ha risposto **Blocca**: si cambia dalle impostazioni del sito, accanto all'indirizzo |

Un avviso che non parte si riprova con attese crescenti; dopo un giorno non si manda più. Le notifiche restano comunque in Regia, sempre. `REGIA_PUSH_INTERVAL` regola ogni quanto si consegnano ([configurazione](configuration.md)).
