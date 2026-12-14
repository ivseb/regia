# Chi fa cosa

Guida per chi amministra l'organizzazione.

Quando accendi un modulo, qualcuno deve poterci lavorare. Se nessuno ha il ruolo giusto, il lavoro si ferma: per
esempio nessuno può scrivere i casi di test, o le BIA restano in bozza perché nessuno le può approvare.

Tu che amministri puoi fare tutto, ma il lavoro non deve dipendere da te. **Chi fa cosa** ti dice dove manca qualcuno.

## Dove si trova

Da **Configurazione** apri **Persone, ruoli e gruppi**, quindi la scheda **Chi fa cosa** in **Persone e accessi**.

Per ogni modulo acceso vedi le azioni di tutti i giorni. Per ogni azione:

- chi la fa oggi, con un ruolo suo;
- con quale ruolo;
- **Nessuno: il lavoro si ferma**, in arancione, quando nessuno a parte te la può fare;
- **Nessuno: resta a chi amministra**, quando l'azione non ferma il lavoro ma resta a te.

## Copertura e responsabilità

Nelle schede **Ruoli** e **Gruppi**, chi amministra l’organizzazione trova **Copertura e responsabilità**. Prima di pubblicare un iter controlla i gruppi senza persone attive, le firme nominali senza supplenza e gli organi senza margine sul quorum. Il margine simula un’assenza. In seduta controlla le presenze effettive. Verifica anche le responsabilità di configurazione con meno di due titolari attivi.

Apri **Regole dell’organizzazione**, seleziona i vincoli adatti e motiva il salvataggio. Le regole riguardano le nuove operazioni della sola organizzazione attiva.

| Se attivi questa regola | Cosa verificare |
|---|---|
| Permessi espliciti | Chi può pianificare tutti i progetti, configurare DevSecOps e amministrare i requisiti |
| Copertura | Destinatari fissi alla pubblicazione, firme indipendenti e quorum all’invio |
| Separazione dei compiti | Per le valutazioni, chi compila e chi decide. Per la BIA, chi prepara e chi firma la singola versione. Per i documenti controllati, autore, revisore e firmatario distinti |
| Benefici | Le nuove misure richiedono una decisione dello sponsor in **Approvazioni** |
| Motivazione | La pubblicazione amministrativa diretta di modifiche sensibili richiede un motivo |

Admin conserva piena operatività. In **Interventi da riesaminare** un altro amministratore può leggere l’operazione, scrivere l’esito e scegliere **Registra riesame**. Il riesame è successivo all’intervento. Vedi anche [continuità delle firme](approvazioni.md) e [simulazione](simula-utente.md).

## Assegnare un ruolo

1. Accanto all'azione premi **Assegna il ruolo**.
2. Se più ruoli danno l'azione, scegli il ruolo.
3. Scegli una persona o un gruppo.
4. Premi **Assegna**.

L'assegnazione finisce nel registro di audit, come quelle fatte dalla scheda dei ruoli.

## Dove te lo ricorda Regia

- **Moduli**: quando accendi un modulo, sotto compare **Chi lavorerà in …?** con le azioni senza nessuno.
  Puoi assegnare subito o più tardi.
- **Inizia da qui**: il passo **Persone** resta aperto finché un'azione che ferma il lavoro non ha nessuno.
- **Da fare**: la voce **Ruoli da assegnare** dice quante azioni puoi fare solo tu.
- Le **BIA da approvare** e le **evidenze da validare** arrivano a te se nessuno ha il ruolo per farlo, con la frase
  «Arriva a te perché nessuno può …».

## Che cosa vedono gli altri

Chi apre una pagina e non può fare l'azione legge quale ruolo serve, chi lo ha (a chi chiedere) e chi concede il
ruolo. Se nessuno ce l'ha, lo legge. Succede nella revisione degli accessi, nella continuità operativa, nei rischi,
negli incidenti, nelle vulnerabilità, nei test e nei rilasci.

## La conformità e la revisione degli accessi

La compliance officer vede le campagne di revisione degli accessi e le loro voci, senza cambiarle: l'esito diventa
un'evidenza dei suoi controlli. Le campagne le lancia e le chiude il **Responsabile degli accessi**.
