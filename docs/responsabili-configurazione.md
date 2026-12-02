# Responsabili della configurazione

In un'azienda grande le configurazioni non le fa una sola persona. I processi li cura chi segue i processi. I questionari li cura chi guida il team che valuta. I cataloghi dei requisiti li cura chi si occupa di sicurezza.

Regia lo permette: chi amministra l'organizzazione sceglie **chi è responsabile di cosa**. Il responsabile cambia solo la sua parte, senza essere amministratore.

## Cosa significa essere responsabile

Un responsabile può cambiare e pubblicare le cose di cui è responsabile. Le altre le può **guardare**, ma non aprirle per modificarle.

Esempio. Paolo è responsabile del processo «Acquisti». Può:

- aprire «Acquisti» e cambiarlo;
- pubblicare una nuova versione;
- vedere gli altri processi nell'elenco.

Paolo **non** può aprire gli altri processi per modificarli. Non può nemmeno creare processi nuovi, a meno che sia responsabile di tutti i processi.

## Di cosa si può essere responsabili

| Area | Cosa comprende |
|---|---|
| Processi | I processi, le loro versioni, le regole e le automazioni |
| Valutazioni e questionari | I team che valutano, i tipi di valutazione e i questionari |
| Requisiti | I cataloghi dei requisiti, le impostazioni e le regole delle deroghe |
| DevSecOps | I gate di rilascio, le vulnerabilità e la politica della pipeline |
| Chi approva | Gli iter di approvazione e lo spostamento dei passi fermi |
| Portale | Le voci del catalogo del portale |
| Organi di governance | Gli organi, i loro membri e il quorum |

Puoi scegliere **tutta l'area** oppure **un solo oggetto**: un processo, un questionario, un catalogo, un iter, una voce del portale, un organo.

DevSecOps si assegna solo per intero.

## Assegnare un responsabile

Solo chi amministra l'organizzazione lo può fare.

1. Apri **Configurazione** → **Persone** → **Responsabili**.
2. Scegli l'area.
3. In **Aggiungi un responsabile** scegli **Tutta l'area** oppure **Un solo oggetto**. Per un oggetto scegli anche quale.
4. Scegli **Un gruppo** o **Una persona**.
5. Premi **Aggiungi**.

Se scegli un gruppo, sono responsabili tutte le persone del gruppo. Anche quelle dei sottogruppi, se la tua organizzazione ha attivato questa opzione. Chi entra nel gruppo diventa responsabile. Chi esce non lo è più.

Per togliere un responsabile premi **Togli** accanto al suo nome e conferma. Le modifiche che aveva già fatto restano. Da quel momento non può più cambiare niente.

Ogni assegnazione e ogni revoca finisce nel registro di audit.

## Il responsabile di un team che valuta

Il responsabile di un team che valuta ha già un incarico, senza che nessuno glielo assegni. Gestisce i **questionari** e i **tipi di valutazione del suo team**. Li modifica e li pubblica.

Un questionario che usano più team di responsabili diversi non è di nessuno dei due. Serve chi gestisce tutte le valutazioni.

## Cosa vede chi è responsabile

- In **Impostazioni** compare **Le mie aree**: l'elenco di ciò che gestisci, con un link per ogni voce.
- Le pagine di configurazione che ti servono compaiono nell'indice e nella ricerca.
- Su ogni scheda trovi **Lo gestisce:** con il nome del gruppo e quante persone ha, per esempio «Sicurezza (4 persone)». Se nessuno è responsabile, decide l'amministratore.
- Nell'elenco dei processi vedi tutti i processi. Puoi aprire solo i tuoi.

## Chi ha già un permesso

Chi ha già il permesso di un'area continua a poter fare tutto in quell'area. Per esempio chi amministra i processi cambia tutti i processi. Gli amministratori dell'organizzazione possono sempre tutto.

Assegnare un responsabile **aggiunge** poteri a una persona. Non ne toglie a nessuno.

## Permessi per i requisiti e per DevSecOps

I requisiti e DevSecOps hanno ora un permesso tutto loro. Prima bisognava dare permessi molto più larghi.

- **Configurare i requisiti**: cataloghi dei requisiti, baseline e regole delle deroghe. Prima serviva il permesso di configurare i processi.
- **Configurare DevSecOps**: regole del gate di rilascio, tempi per correggere le vulnerabilità, politica della pipeline e soglie DORA. Prima serviva il permesso di gestire il catalogo dell'architettura.

Ci sono due ruoli pronti: **Responsabile dei requisiti** e **Responsabile DevSecOps**. Li trovi in **Configurazione** → **Persone** → **Ruoli**.

Chi aveva già il permesso di prima non perde niente. Chi configura i processi configura anche i requisiti. Chi gestisce il catalogo dell'architettura configura anche DevSecOps. Vale anche per i token API.

Nella pagina dei ruoli i permessi sono divisi per area. Sotto ognuno c'è una frase che comincia con «Chi ha questo permesso…» e spiega cosa permette.

## Quando serve chiedere a qualcuno

Se una richiesta è su una versione vecchia del processo e non puoi spostarla, Regia ti dice a chi chiedere: **il nome di chi è responsabile di quel processo**. Se non c'è nessuno, ti dice di chiedere all'amministratore.

## Domande frequenti

**Posso assegnare più responsabili allo stesso oggetto?**
Sì. Sono tutti responsabili con gli stessi poteri.

**Un responsabile può nominarne un altro?**
No. Lo fa solo chi amministra l'organizzazione.

**Un responsabile di tutta un'area può creare cose nuove?**
Sì: nuovi processi, nuovi cataloghi, nuove voci. Chi è responsabile di un solo oggetto no.

**Cosa succede se il responsabile lascia l'azienda?**
Perde l'accesso insieme al resto. L'oggetto resta senza responsabile e decide l'amministratore. Conviene assegnare un gruppo: così il responsabile non è mai una sola persona.
