# Deroghe ed eccezioni

Deroghe ai requisiti, eccezioni sulle vulnerabilità e piani di rimedio seguono le stesse regole: una **classe** dice quanto può durare, quante volte si rinnova, con quanto preavviso e chi la decide. Tutte le scadenze stanno in un unico elenco, **Scadenze**.

## Le classi di deroga

In **Configurazione, Deroghe ed eccezioni** si creano le classi. Ognuna ha:

- **A che cosa si applica**: requisiti, vulnerabilità, piani di rimedio.
- **Condizione**: quando la classe vale (per esempio «gravità alta o critica»). Si scrive con lo stesso costruttore di condizioni usato in «Chi approva».
- **Durata massima** in giorni.
- **Rinnovi consentiti**: quante volte si può rinnovare.
- **Preavviso** in giorni: da quando si può rinnovare e quando parte l'avviso di scadenza.
- **Organo** che decide e se la decisione va **ratificata in seduta**.
- **Fonte**: la politica o la norma da cui deriva, per chi controlla.

Senza una classe valgono i limiti generali dell'istanza e i rinnovi sono illimitati. Solo chi amministra l'istanza, i processi o DevSecOps crea e modifica le classi.

## Chi approva

Nelle regole di «Chi approva» si può chiedere `classe_deroga: nome_della_classe`: così una classe va al comitato, le altre a un referente.

## Rinnovare

Una deroga o un'eccezione si rinnova negli ultimi giorni di preavviso, o fino a 30 giorni dopo la scadenza. Il rinnovo è una richiesta nuova, che eredita la classe e conta come rinnovo. Finché non è decisa, la vecchia resta valida; quando è approvata diventa «rinnovata» e passa il testimone. Oltre il numero massimo di rinnovi della classe il sistema rifiuta: serve una richiesta nuova con una motivazione nuova.

## Piano di rimedio

Per le vulnerabilità alte o critiche, al posto di una semplice eccezione si può presentare un **piano di rimedio**: una data obiettivo e una serie di tappe, ciascuna con azione, scadenza e responsabile. Le critiche richiedono una classe che ammetta i piani. Quando una tappa è in ritardo il responsabile riceve un avviso, una volta sola, e l'applicazione riporta il fatto `tappe_in_ritardo`. Chi è responsabile segna la tappa come fatta, con una nota.

## Scadenze

La pagina **Scadenze** raccoglie deroghe, eccezioni, piani, tappe e le deroghe dei gate di rilascio, con filtri per tipo, organo, stato e finestra di giorni; è raggruppata per mese. Da lì si rinnova, si revoca o si segna una tappa. Le scadenze che toccano te compaiono anche in «Da fare», nella sezione «In scadenza».

## Ratifica

Se l'organo decide fuori seduta, la decisione può tornare in seduta per essere ratificata: vedi [Approvazioni](approvazioni.md).
