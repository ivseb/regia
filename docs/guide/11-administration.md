# Persone, ruoli e processi

*Capitolo 11 · Video 3:48 · per chi amministra Regia*

[![Guarda il video: Persone, ruoli e processi (3:48)](video/11-administration.it.jpg)](video/11-administration.it.mp4)

## In questo capitolo

- Far entrare una persona: invito, ruoli, gruppo.
- Cambiare chi approva: aggiungere una soglia o un passaggio, leggere «Cosa cambia se pubblichi», pubblicare e tornare indietro.
- Guardare i processi (fasi, passaggi, controlli) e rendere obbligatorio un campo con il percorso guidato.
- Sapere dove stanno i moduli, la seconda approvazione e il registro di audit.
- Avere in fondo la **mappa** di tutto ciò che si configura e dove: è il punto d'arrivo dei «Si può configurare» degli altri capitoli.

## Prima di cominciare

- Serve il ruolo **Amministratore del tenant**. Un amministratore passa ogni controllo: pubblica direttamente, con la motivazione registrata nel registro di audit ([L'amministratore può tutto](../admin-ex-officio.md)).
- Chi non è amministratore vede le stesse pagine in sola lettura, oppure vede solo quelle di cui è responsabile ([Responsabili della configurazione](../config-owners.md)).
- Tutto ciò che segue è la configurazione di Demo S.p.A.: fasi, campi, ruoli e approvatori sono **quelli dell'organizzazione**, non del prodotto.

## Il caso

In Demo S.p.A. entra Matteo Rinaldi, che lavora nel team Mobile. L'amministratore deve dargli un accesso, con i ruoli giusti.

Nello stesso giorno Giulia Bassi, della Finanza, chiede una regola in più: sopra una certa cifra, un trasferimento di budget deve passare anche da lei. L'amministratore la aggiunge, la verifica e la pubblica. Poi, per provare, torna alla versione precedente.

## Che cosa si vede nel video, passo per passo

### 1. Persone

**Passo 1. Configurazione.**
- Dove: **Configurazione**, in basso a sinistra del menu. La pagina riunisce ogni impostazione, per obiettivo («Cosa vuoi fare?») e con la ricerca per nome.
- Perché: si cerca ciò che si vuole ottenere, non il nome tecnico della pagina.

**Passo 2. Organizzazione.**
- In **Configurazione** apri **Organizzazione**: **Organigramma**, **Persone** e **Chi può fare che cosa** ([L'organigramma](../organization-chart.md)).
- In **Persone** l'elenco dice per ciascuno il reparto, che cosa può fare e da quale gruppo gli arriva. Si filtra per reparto e per gruppo.

**Passo 3. Aggiungere una persona.**
- Dove: **Aggiungi persona** a destra, sopra l'elenco. Si scrive l'email (`matteo.rinaldi…@demo.test`) e il nome, Matteo Rinaldi.
- Perché: la persona non ha ancora un account; l'invito lo crea dormiente fino all'accettazione.

**Passo 4. Ruolo e gruppo.**
- Nello stesso pannello si spunta **Editor** (il ruolo di tutti i giorni: lavora su richieste, work package e commenti) e si entra nel gruppo **Tecnologia**.
- Anche senza un ruolo assegnato direttamente, una persona può ricevere permessi dai gruppi e dalle unità di cui fa parte. Nella scheda della persona puoi controllare quali permessi ha, dove valgono e fino a quando.
- Se il collaboratore lavora soltanto in un reparto, assegna l'incarico su quel reparto. L'appartenenza alla società da sola non estende i permessi a tutte le divisioni.

**Passo 5. Verifica prima di invitare.**

Controlla indirizzo, gruppo e ruolo. Il video si ferma su **Invita** e chiude il modulo senza generare un collegamento. Se devi davvero invitare una persona, consegna il collegamento monouso solo al destinatario.

Per controllare un singolo elemento, cerca la sua chiave in [Ruoli sui singoli elementi](../impersonate-user.md). Apri **Allegati, export e campi** per i dettagli. Prima di spostare una persona, prova il trasferimento in [Identità aziendale](../corporate-identity.md#simulare-ingresso-trasferimento-e-uscita).

**Passo 6. Chi può fare che cosa.**
- I ruoli di sistema (Editor, Auditor, Amministratore di processo, Finanza…) non si modificano: si duplicano e si cambia la copia. Il ruolo vale per una persona o per un intero gruppo.
- Esempio: **Finanza** prepara i budget e vede le tariffe.
- **Che cosa trova nel menu**, nella scheda del ruolo, elenca le aree che vede chi lo ha. Regia propone, tu tieni o cambi; con **Torna alla proposta** si ricomincia. Non cambia i permessi: il resto si trova con la ricerca.

In **Attività** verifica per ciascun modulo chi può intervenire. Dove non c'è nessuno, scegli una persona o un gruppo con **Scegli chi la fa**.

In **Ruoli** o **Gruppi** apri [Copertura e responsabilità](../who-does-what.md). Controlla firme senza supplenza, gruppi vuoti e margine sul quorum. Le regole di separazione dei compiti possono cambiare per organizzazione. In **Interventi da riesaminare** un altro amministratore registra l’esito dopo l’operazione. Admin mantiene tutti i poteri.

### 2. Chi approva

**Passo 7. La pagina «Chi approva».**
- Dove: **Configurazione** → **Chi approva**. Una pagina sola con ogni flusso di approvazione: richieste, progetti, budget, rischi, eccezioni, gate. Chi firma, in che ordine, sopra quale importo.
- Le regole che puoi gestire hanno il pulsante **Modifica**; le altre sono in sola lettura.

**Passo 8. Spostamenti tra le voci di un budget.**
- Il flusso «Spostamenti tra le voci di un budget» è gestito dalla Finanza. Fino a 10.000 € nessuno firma; sopra, firma la PMO.

Espandi la riga **Spostamenti tra le voci di un budget** e controlla la regola in vigore prima di scegliere **Modifica**.

**Passo 9. Aggiungere una soglia.**
- **Modifica** apre i selettori. **Aggiungi una soglia** inserisce una riga prima di «Oltre», con gli stessi approvatori dell'ultima. Si scrive 50000 nel campo dell'importo.
- Con **Aggiungi chi approva insieme** si aggiunge un secondo firmatario sullo stesso passaggio: si cerca **Finanza** e si sceglie. Con **Aggiungi chi approva dopo** si aggiunge invece un passaggio successivo.

**Passo 10. «Cosa cambia se pubblichi».**
- Prima di pubblicare, un riquadro lo dice a parole: nuova soglia «Fino a 50.000 €»: PMO; oltre 50.000 €: PMO e Finanza. Le approvazioni già aperte tengono le vecchie regole.

**Passo 11. Pubblica.**
- **Pubblica** rende efficace la regola. Un amministratore pubblica direttamente; per gli altri serve una seconda persona ([Quattro occhi](../four-eyes.md)).

**Passo 12. Versioni precedenti.**
- Sotto la regola, **Versioni precedenti** elenca chi ha scritto ciascuna versione e quando. Ogni modifica finisce anche nel registro di audit.

**Passo 13. «Torna a questa versione».**
- Accanto a ogni versione, **Torna a questa versione** riporta le regole di quella. Nel video si sceglie la prima, quella di partenza: il riquadro «Cosa cambia se pubblichi» dice che la soglia a 50.000 € sparisce.

**Passo 14. Pubblica di nuovo.**
- Si pubblica: nasce una nuova versione con le vecchie regole e le versioni precedenti restano nell'elenco ([Tornare a una versione precedente](../restore-version.md)). Alla fine la configurazione è come all'inizio.

### Chi può sostituire chi firma

Per una [fase protetta del progetto](04-projects.md) controlla i passi in ordine. Con **Ne basta uno**, due persone abilitate nello stesso gruppo possono coprirsi da subito. Per richiedere entrambe le firme scegli **Devono firmare tutti**. Per coprire solo le ferie usa una delega con inizio e fine.

Per una verifica indipendente separa consegna e verifica in due passi. Nel secondo scegli **Ne basta uno** e attiva **Verifica indipendente**. Verifica i nomi disponibili nel piano. Chi ha contribuito ai lavori può essere escluso anche se appartiene al gruppo dei verificatori. Admin può sempre intervenire d’ufficio con motivazione. Il registro conserva l’intervento.

### 3. Processi

Per cambiare fasi, dati e legami di un elemento parti da **Configurazione** → **Come funzionano gli elementi**: sta tutto in una pagina ([Come funzionano gli elementi](../elements.md)). L'editor dei passi qui sotto serve per i casi particolari.

**Passo 15. L'elenco dei processi.**
- Dove: **Configurazione** → **Processi**. Ogni tipo di elemento ha il suo (richiesta, progetto, story, incidente…) con versione, elementi attivi e responsabile. Si apre «Ciclo di vita della domanda», quello delle richieste.

**Passo 16. L'editor.**
- Scheda **Editor**: disegna le fasi e i passaggi tra loro. Le modifiche vanno in una **bozza** (versione 5 se la corrente è la 4); le richieste restano sulla versione in vigore finché non si pubblica. **Aggiungi un passaggio**, **+ Fase**, **+ Nuova transizione**, annulla e ripeti.
- Le altre schede: **Chi approva** di questo processo, **Avvisi**, **Definizione**, **Opzioni avanzate**.

**Passo 17. I controlli.**
- Sotto il disegno, **Controlli**: condizioni da superare per un passaggio, per esempio «Stima di costo presente». Se non sono vere, il pulsante resta visibile ma bloccato, con il messaggio.

**Passo 18. Rendi obbligatorio un campo.**
- È una piccola modifica e si annulla: **Configurazione** → **Azioni pronte** → **Rendi obbligatorio un campo**. Si sceglie il processo (Ciclo di vita della domanda), la fase da raggiungere (**Approvazione**) e il campo (**Benefici attesi**).
- **Avanti** mostra l'anteprima in parole semplici: quante richieste cambiano versione, quali fasi. Nel video ci si ferma qui: **Indietro** o chiudere la pagina non pubblica nulla.

### 4. Moduli, seconda approvazione, registro

**Passo 19. Moduli.**
- Dove: **Configurazione** → **Moduli**. Accende o spegne intere aree. Un modulo spento sparisce dal menu, dalla ricerca ⌘K e dalle pagine; i dati si conservano. Anche il **Timesheet** si spegne da solo: spariscono ore, approvazioni delle settimane, report e tariffe in Finanza; board, team e capacità restano.

**Passo 20. Modifiche da approvare.**
- Dove: **Configurazione** → **Modifiche da approvare**. In «Cosa passa dalla seconda approvazione» si spuntano i tipi di modifica che chi non è amministratore deve far approvare a un secondo responsabile; quelle senza spunta si pubblicano subito.

### 5. Verifica il portale come Luca

In **Simula un utente** cerca Luca Neri, leggi la scheda e scegli **Vedi come · sola lettura**. Confronta il menu e le azioni del [portale Business](02-requests.md) con i suoi ruoli effettivi. La barra identifica la persona simulata.

Per compiere operazioni reali torna prima al tuo account e scegli **Opera come Luca Neri**. Usa dati di prova per il collaudo. Il registro distingue chi esegue la simulazione e chi è simulato. Con **Torna …** ritrovi la piena operatività di Admin.

![Ruoli di Luca prima di entrare in simulazione](img/11-administration.it.jpg)

### 6. Verifica il registro di audit

**Passo 21. Registro di audit.**
- Dove: **Configurazione** → **Registro di audit**. Per ogni evento: chi, quando e che cosa, a parole. Si filtra per azione, area, autore e date; **Verifica la catena** controlla che nessun evento sia stato alterato; **Esporta in CSV**. Qui compaiono le modifiche appena fatte.

**Passo 22. Una frase finale.**
- Ruoli, approvatori, fasi dei processi e campi obbligatori sono quelli di questa organizzazione: li cambi in Configurazione.

## Si può configurare

Questa è la mappa. Tutto si trova in **Configurazione**; la ricerca in cima trova anche per obiettivo.

| Che cosa | Dove | Note |
|---|---|---|
| Reparti, persone, gruppi, ruoli | **Organizzazione** | Ruoli di sistema non modificabili: si duplicano. I ruoli sui singoli elementi hanno una pagina loro ([Responsabili della configurazione](../config-owners.md)). |
| Accesso aziendale e verifica in due passaggi | **Accesso e sicurezza** | Il collegamento con i gruppi aziendali si sceglie dentro ogni gruppo ([Identità aziendale](../corporate-identity.md)). |
| Chi approva | **Chi approva** | Richieste, progetti, budget e trasferimenti, rischi, deroghe ai requisiti, eccezioni di vulnerabilità, gate DevSecOps: soglie, passaggi in serie, firmatari insieme, termine in giorni lavorativi ([Approvazioni](../approvals.md)). |
| Versioni di una regola | **Chi approva** → Versioni precedenti | «Torna a questa versione» ([Torna a una versione precedente](../restore-version.md)). |
| Fasi, passaggi, controlli, avvisi | **Processi** | Un processo per tipo di elemento; bozza e pubblicazione; «Riporta la vN in bozza». |
| Campi obbligatori | **Azioni pronte** → Rendi obbligatorio un campo | Percorso guidato con anteprima ([Azioni pronte](../ready-actions.md)). |
| Campi | **Campi** | Campi personalizzati degli elementi, anche calcolati da una tabella o da una percentuale ([Campi](../fields.md)). In fondo, le **Motivazioni di una richiesta**: rinomina, riordina, togli e aggiungi le voci fra cui sceglie chi la apre. |
| Valutazioni, requisiti, gate | **Valutazioni**, **Requisiti**, **DevSecOps** | Questionari, requisiti e regole dei rilasci. |
| Aree dell'organizzazione | **Moduli** | Acceso e spento, senza perdere dati. |
| Portale delle richieste | **Portale** | Che cosa vede chi chiede. |
| Calendari | **Calendari** | Giorni lavorativi e festivi, usati anche dai termini. |
| Automazioni | **Automazioni** | Regole «quando… allora…» ([Automazioni](../automations.md)). |
| Seconda approvazione | **Modifiche da approvare** | Quali modifiche di chi non è amministratore aspettano un secondo ([Quattro occhi](../four-eyes.md)). |
| Registro di audit | **Registro di audit** | Filtri per area; in ogni pagina, «Ultime modifiche qui» e «Ripristina questi valori» ([Registro delle modifiche](../changelog.md)). |

Nelle altre guide, ogni «Si può configurare» rimanda a una riga di questa tabella.

## Buono a sapersi

- Un amministratore pubblica direttamente e il registro lo annota («pubblicata senza seconda approvazione»); chi non lo è passa dalla seconda approvazione, se la modifica è nell'elenco.
- Le approvazioni già aperte mantengono le regole con cui sono nate: la nuova regola vale da ora in poi.
- Gli inviti non partono per email: il collegamento si copia e si consegna.
- Tornare a una versione non cancella nulla: crea una versione nuova.

## Per approfondire

- [Approvazioni](../approvals.md)
- [Quattro occhi](../four-eyes.md)
- [Tornare a una versione precedente](../restore-version.md)
- [Registro delle modifiche](../changelog.md)
- [Responsabili della configurazione](../config-owners.md)
- [Automazioni](../automations.md)
- [L'amministratore può tutto](../admin-ex-officio.md)

## Capitolo successivo

[Capitolo 12: L'esempio Voltaria](12-voltaria-example.md): un'organizzazione intera dall'inizio alla fine.
