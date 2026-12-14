# Simulare un utente

Chi amministra l'organizzazione vede tutto e può fare tutto: per mostrare Regia a qualcuno è troppo. Con **Simula un utente** entri nei panni di un'altra persona: vedi il suo menu, le sue cose da fare e i comandi che ha lei. Poi torni te stesso con un clic.

Serve soprattutto nelle demo e nei collaudi: «se entriamo come sicurezza vediamo questo, se entriamo come project manager vediamo quest'altro e possiamo fare quest'altra operazione». Non toglie nulla all'amministratore: appena torni te stesso hai di nuovo tutti i tuoi poteri.

## Come si usa

1. In fondo al menu di sinistra, sopra il tuo nome, scegli **Simula un utente**. Lo vede solo chi amministra l'organizzazione.
2. Cerca la persona per nome, email, ruolo o team, oppure mostra solo un profilo, per esempio «Sicurezza operativa».
3. Leggi la scheda della persona e scegli **Entra come …**.

Regia riparte dall'inizio come quella persona. In basso resta una barra: **Stai vedendo Regia come …**, con i suoi profili.

- **Cambia persona** riapre la scelta: passi da una persona all'altra senza tornare prima te stesso.
- **Torna …** chiude la simulazione.

Da **Configurazione → Persone e accessi**, nella scheda di una persona, **Entra come questa persona** apre la scelta già su di lei.

## Collaudare il portale Business

Con dati fittizi, scegli un richiedente e verifica che ritrovi la sua richiesta, lo stato dopo la firma dello sponsor e l’eventuale collegamento al progetto. Confronta il risultato con i ruoli nella scheda della persona. Le azioni eseguite in simulazione producono effetti reali. Per una verifica di sola visibilità fermati prima di salvare o decidere. Esci dalla simulazione e confronta [Chi fa cosa](chi-fa-cosa.md) con i permessi attesi. Il [tutorial di amministrazione](guide/11-amministrazione.md) mostra l’ingresso e il ritorno ad Admin.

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

- **Sei quella persona.** Permessi, visibilità, menu e «Da fare» sono i suoi. Quello che fai resta a suo nome: una decisione, un commento, un passaggio di fase.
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
| `POST /api/v1/admin/impersonation` con `{"member_id": "…"}` | entra nei panni della persona (`204`) |
| `DELETE /api/v1/admin/impersonation` | torna se stessi (`204`) |

Servono la sessione del browser e il permesso di amministrare l'organizzazione: con un token API rispondono `403` (`auth.session_required`). Durante la simulazione `GET /api/v1/me` porta `impersonated_by` con chi amministra, e le operazioni sull'identità rispondono `403` con il codice `auth.impersonating`. Negli eventi di audit il campo `impersonated_by` del payload è il membro che simulava.
