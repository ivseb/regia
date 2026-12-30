# Indicatori e monitoraggio per eccezione

Questa pagina spiega come si definiscono gli indicatori in Regia e come si usano per seguire i progetti partendo da ciò che non va.

## L'idea

Un indicatore è un **rapporto tra due numeri in un periodo**, con un obiettivo e due soglie. Per esempio: requisiti rilavorati su requisiti verificati, nell'ultimo trimestre, con obiettivo 10% o meno. Regia lo calcola dai dati che ha già. Non c'è un modulo da compilare e non serve un foglio di calcolo.

## Le misure

Numeratore e denominatore si scelgono da un elenco di **misure**, ognuna con i suoi parametri. Non si scrive codice né SQL:
- **elementi** che rispondono a una ricerca di Regia, per esempio `tipo: bug`. È la misura generica;
- **celle dei requisiti** verificate, respinte o rilavorate;
- **rilasci in produzione**, anche solo quelli seguiti da un incidente;
- **team**, anche solo quelli con un membro in un ruolo, per esempio il referente di sicurezza;
- **applicazioni**, anche per criticità o con una valutazione conclusa di un certo tipo negli ultimi giorni;
- **vulnerabilità aperte** per gravità, con il conteggio, l'età media e l'età massima;
- **progetti fuori tolleranza** su tempi, budget, perimetro o qualità.

Un indicatore si può scomporre per un campo, per esempio i difetti per fase di rilevamento.

## Obiettivo e soglie

Ogni indicatore dice se un valore alto è buono o cattivo, e ha due soglie: attenzione e allarme. Lo stato si mostra con il colore e con il testo. Senza dati lo stato è **nessun dato**, mai verde.

Ogni indicatore ha anche un campo **fonte**, che dice da quale regola nasce, per esempio la procedura locale o il minimo di gruppo sulla sicurezza.

## Chi li legge

Ogni indicatore dice **chi riguarda**: un'area di lavoro, la stessa del menu, oppure tutti. Nel Cruscotto ognuno trova solo gli indicatori delle aree in cui lavora: chi segue le richieste non legge le vulnerabilità aperte, chi segue la sicurezza sì. Chi amministra li legge tutti, divisi per area.

L'area dice a chi serve l'indicatore. I dati riservati restano protetti dal loro permesso: il numero delle vulnerabilità e dei pentest scaduti lo legge solo chi può vedere le vulnerabilità, anche fra chi configura gli indicatori.

Gli indicatori senza un valore stanno in fondo, in una riga sola. Le schede **Monitoraggio** e **Indicatori** compaiono quando c'è qualcosa da leggere: un indicatore con un valore o un progetto in corso.

L'indicatore «team con un referente di sicurezza» resta senza valore finché nessuna persona ha quella funzione: un'organizzazione che non la usa non è in allarme.

## Il pacchetto di partenza

In **Configurazione → Indicatori**, il pulsante **Aggiungi il pacchetto di partenza** crea dieci indicatori:
- requisiti rilavorati;
- difetti per fase;
- rilasci che causano incidenti;
- team con un referente di sicurezza;
- prodotti con valutazione del rischio;
- critiche aperte;
- alte aperte;
- età delle critiche e delle alte;
- pentest scaduti, sulle applicazioni che secondo la cadenza dei [test di sicurezza](security-testing.md) li richiedono;
- progetti fuori tolleranza.

Alcuni hanno bisogno di una scelta della tua organizzazione, per esempio il tipo di valutazione che vale come «valutazione del rischio» o il campo della fase dei difetti. Finché manca, l'indicatore dice «Da completare» e indica cosa scegliere.

Regia ricalcola gli indicatori ogni ora. Chi amministra può ricalcolarli subito.

## Il monitoraggio per eccezione

La scheda **Monitoraggio** del Cruscotto, accanto a **Indicatori**, mostra, nell'ordine:
1. gli indicatori in allarme o in attenzione;
2. i progetti fuori tolleranza su tempi, budget, perimetro e qualità, con il motivo;
3. il confronto tra speso e previsto.

Il **semaforo della qualità** di un progetto è rosso se le sue applicazioni hanno vulnerabilità critiche aperte, oppure se i difetti bloccanti aperti superano la soglia scelta in Configurazione → Indicatori. È giallo se ci sono vulnerabilità alte aperte.

Un organo di tipo **monitoraggio**, per esempio una riunione di avanzamento ogni due settimane, riceve all'ordine del giorno i progetti fuori tolleranza alla convocazione della seduta. Così la riunione parte da chi ha un problema, non da un giro di tavolo.

Il cruscotto mostra quanti indicatori sono fuori soglia.

## Per chi sviluppa

- **API:**
  - `/api/v1/indicators`: catalogo, pacchetto, calcolo, riepilogo, impostazioni della qualità;
  - `/api/v1/monitoring`.
- **Migrazioni:** 0346-0347, 0649.
- **Chi li legge:** `internal/modules/report/indicators/audience.go`; le aree della persona da `profile.WorkAreas`.
- **Misure nuove:** si registrano con `RegisterMeasure` del servizio report; `Read` è il permesso sui dati contati.
- **Registro:** le azioni sono `report.indicator.*`.
