# Il processo regolato: guida per chi adotta il modello «SDLC regolato»

Questa guida è per chi amministra un'organizzazione in cui lo sviluppo del software segue regole scritte: dimensione del progetto, documenti richiesti, firme ai cancelli, change autorizzati dal CAB, sicurezza per classe. Il modello «SDLC regolato» porta tutto questo in Regia in un colpo solo, con **contenuti d'esempio generici**. Non sono i vostri: servono a vedere il processo funzionare e a sostituirli un pezzo alla volta con i vostri questionari, il vostro catalogo e le vostre soglie.

Ogni passo descritto qui sotto è provato da `web/e2e/delivery/sdlc-regulated.spec.ts`, che parte da un'organizzazione vuota e percorre i tre casi: il progetto grande, il correttivo e la vulnerabilità critica.

## Come si applica

1. **Configurazione → Inizia da qui** (`/settings/setup`).
2. Scegli **Richieste, progetti e rilasci con controlli**, spunta la casella se siete una banca o un'assicurazione e premi **Vedi che cosa si prepara**: l'anteprima elenca, per tipo, ciò che il modello aggiungerebbe e ciò che c'è già.
3. **Prepara l'organizzazione**. Oltre a questo modello si applica «Dal demand al progetto». Si può fare anche a un'organizzazione già avviata: crea solo ciò che manca e non tocca ciò che avete già scritto (nell'anteprima è «già presente»). Riapplicarlo non duplica niente.

Da riga di comando: `regia tenant apply-model --slug <organizzazione> --model regulated_sdlc`.

## Cosa accende il modello

**Moduli.** Demand e portafoglio, lavoro, knowledge, DevSecOps, rischi e conformità, architettura, continuità e gestione dei test.

**Organi di governo.** Comitato investimenti, Design Authority (prenotabile), CAB, CAB ristretto per le emergenze, comitato rischi. Nascono vuoti e senza sedute: in **Organi e sedute** aggiungete i membri, e chi gestisce l'organo pubblica le sue finestre ([Agenda degli organi](body-agenda.md)).

**Campi del progetto.**
- Dimensione del progetto (grande, media, piccola), scritta dal questionario di dimensione. Si può cambiare a mano scrivendo il motivo.
- Metodologia (cascata, agile, correttiva), esposizione (Internet o interna), e le domande del dossier: dati personali, uso di AI, uso del cloud, fornitori esterni, funzione critica, coinvolgimento della Design Authority.
- **Classe di sicurezza**, calcolata: il tipo di intervento e l'esposizione danno «Critica» o «Medio-bassa». Non si scrive a mano; si può forzare con una motivazione.
- Giorni di sviluppo e budget di sviluppo, con due campi calcolati: i **giorni di test** (25% dei giorni di sviluppo) e il **budget di automazione** (10% del budget). I tassi sono d'esempio: si cambiano in Configurazione, Campi.
- Il tipo di intervento ha le opzioni «Prodotto nuovo», «Cambio maggiore», «Cambio minore», «Correttivo», «Aggiornamento di sicurezza» e «Configurazione» (le opzioni di sistema si rinominano, non se ne aggiungono di doppie).

**Criticità delle applicazioni.** Quattro etichette d'esempio: marginale, rilevante, importante, vitale.

**Questionari e valutazioni.** Sei questionari d'esempio, ciascuno con il suo tipo di valutazione e il suo team:
- dimensione del progetto (sei domande sì/no pesate: dal punteggio esce piccola, media o grande);
- coinvolgimento della Design Authority;
- sicurezza del progetto, con domande già legate al dossier;
- checklist infrastrutturale;
- privacy (si apre solo se il progetto tratta dati personali);
- rischi dell'AI (si apre solo se il progetto usa AI).

Dimensione e coinvolgimento della Design Authority **si chiudono da soli** con l'esito calcolato dalle risposte: nessuno deve confermarli. Le altre le decide il team, che guarda ciò che le risposte non dicono. Si cambia in Configurazione → Valutazioni, «Chi decide l'esito».

Le regole di apertura stanno nel processo del progetto: alla nascita si aprono dimensione e coinvolgimento della Design Authority; a dimensione conclusa, la sicurezza se la classe è critica o il progetto è medio o grande, e la checklist infrastrutturale per medi e grandi. Sono valutazioni **del progetto intero**: non se ne apre una per ogni applicazione toccata. Il parere di conformità si apre **una volta sola per progetto**, e solo se il progetto tocca una funzione critica.

**Catalogo dei requisiti.** Un catalogo d'esempio di requisiti di sicurezza generici, con metodo di verifica, team verificatore e fonte. Il responsabile di ogni requisito segue il team verificatore del catalogo.

**Processi e piani.** La cascata a sette fasi (Requisiti, Analisi funzionale, Analisi tecnica, Sviluppo, Test e accettazione, Deployment, Verifiche post-deployment) diventa il modello di piano predefinito, se nessuno ne aveva scelto un altro. Nasce anche il modello di piano «correttiva» (Analisi, Correzione, Test, Rilascio) e la variante **Progetto correttivo** del processo, che si sceglie con la metodologia «Correttiva».

**Piano documentale.** Tredici righe: per ogni documento, la condizione (dimensione, metodologia, dati del dossier), la fase, chi lo scrive e, se serve, chi lo approva. Sicurezza, privacy e AI non hanno un documento a parte: valgono i loro questionari. Ogni documento ha **una firma o nessuna**:

| Documento | Quando serve | Chi lo scrive | Chi lo approva |
|---|---|---|---|
| Requisiti di business | sempre, non nei correttivi | referente di business | project manager |
| Analisi funzionale | sempre, non nei correttivi | analista tecnico | referente di business |
| Analisi tecnica | progetti medi e grandi | analista tecnico | project manager |
| Strategia di test | progetti grandi | responsabile del team | referente di business |
| Statement architetturale | se la Design Authority è coinvolta | Architetture | nessuno |
| Autorizzazione all'uso del cloud | se il progetto usa il cloud | Architetture | Sicurezza |
| Manuale utente | prodotto nuovo | referente di business | nessuno |
| Note di rilascio, passaggio di consegne | sempre, non nei correttivi | project manager | nessuno |
| Revisione post-implementazione dell'architettura | se la Design Authority è coinvolta | Architetture | nessuno |
| Chiusura formale del progetto | sempre, non nei correttivi | referente di business | nessuno |
| Esito dei test di regressione | correttivi | responsabile del team | nessuno |
| Note di rilascio della correzione | correttivi | project manager | nessuno |

Il progetto non si chiude finché manca uno dei documenti richiesti, correttivi compresi.

**Chi approva.**
- Cancello di fase: uno solo, prima dello sviluppo, e **senza firma**. Si apre da solo quando sono approvati tutti i documenti richiesti fino a quel punto; se ne manca uno, dice quale. Il correttivo non ha cancelli.
- Change request del progetto: la firma il referente di business.
- Lo sponsor non firma niente dentro il progetto: ha già deciso quando la richiesta è stata approvata.
- Budget oltre 500.000 euro: comitato investimenti.
- Change: restano le regole dei moduli (standard con modello valido senza firma, rischio alto al CAB, emergenza al CAB ristretto, il resto al responsabile dell'applicazione). L'accettazione dei test (UAT) va al referente di business.

**Vulnerabilità e rilascio.**
- Tempi di correzione 30, 60 e 90 giorni per critiche, alte e medie, uguali per ogni criticità; eccezioni fino a 365 giorni.
- **Gate di produzione** (blocca): requisiti verificati o con deroga; versione analizzata, senza vulnerabilità critiche, alte o medie; nessun segreto, difetto grave del codice o configurazione insicura; test del change eseguiti e superati; change autorizzato; finestra di rilascio (martedì e giovedì sera, oppure la finestra del change; l'emergenza autorizzata non la rispetta; blocco dei rilasci dal 22 dicembre al 2 gennaio); UAT firmato dal business (non per i change d'emergenza né per quelli standard, già preapprovati e collaudati); test di sicurezza fatto (solo per i prodotti nuovi e i cambi maggiori). Una versione mai analizzata non passa. Le vulnerabilità contano **anche senza correzione disponibile**: per quei casi ci sono l'eccezione e il piano di rimedio. Il change d'emergenza autorizzato passa anche fuori finestra e nel blocco di fine anno.
- **Gate di collaudo** (avvisa): solo le vulnerabilità critiche o alte.

**Test.** Criteri di uscita predefiniti per i cicli di test (nessun difetto bloccante aperto, tutto eseguito) e cadenza dei test di sicurezza per criticità: 12, 24 e 36 mesi.

**Deroghe.** Tre classi: deroga a un requisito (90 giorni, un rinnovo), eccezione su una vulnerabilità (180 giorni, comitato rischi), piano di rimedio (365 giorni, comitato rischi, ratifica in seduta).

**Change standard.** Due modelli d'esempio, **in bozza e non approvati**: finché il CAB non ne approva uno, il catalogo è vuoto e nessun change si autorizza da solo.

**Cosa il modello non fa.** Non porta il catalogo DORA, non crea la campagna d'esempio, non importa il catalogo dei requisiti da CSV.

## Prima di cominciare: due cose da indicare

Il modello crea le regole, non le persone. Lo spazio dei documenti c'è già: se l'organizzazione non ne ha uno, il modello crea «Documenti dei progetti», dove nascono le pagine del piano documentale. Se preferite un altro spazio, indicatelo in Configurazione, Piano documentale.
1. **Le persone e i ruoli.** Il project manager, il referente di business e gli analisti si indicano sul progetto, in «Persone e ruoli». Chi manca lascia i documenti senza autore o senza chi li approva, e il piano documentale lo dice.
   Un documento nato quando il progetto non aveva ancora il ruolo (per esempio il referente di business) riceve autore e approvatore appena il ruolo viene assegnato.
2. **Team e applicazioni.** Importa le applicazioni da CSV (codice, nome, team, criticità): i team nascono insieme, e ognuno ha lo spazio dei suoi test.

## Percorso 1: il progetto grande

Un portale per i clienti, su Internet, con dati critici. Chi agisce: il project manager, l'analista tecnico e il referente di business (nella prova, Luca Neri, che usa solo il portale).

1. **Il progetto nasce** dal modello di piano a sette fasi. Si aprono da soli i due questionari della nascita: dimensione e coinvolgimento della Design Authority. Indicate sul progetto il project manager e il referente di business.
2. **La dimensione.** Si compila il questionario di dimensione e lo si invia: con tutte le risposte «sì» l'esito è «Grande», la valutazione si chiude da sola e la dimensione si scrive sul progetto.
3. **La classe di sicurezza.** Indicate il tipo di intervento («Prodotto nuovo»), l'esposizione («Internet») e la metodologia («Cascata»): la classe di sicurezza si calcola da sola e dice **«Critica»**. Con 100 giorni di sviluppo i giorni di test sono 25; con 200.000 euro il budget di automazione è 20.000.
4. **Le valutazioni aperte.** A dimensione conclusa si aprono la sicurezza del progetto e la checklist infrastrutturale. Finché sono aperte il progetto non può passare «In esecuzione».
5. **I documenti e il cancello.** Nella scheda **Documenti** il piano chiede i documenti del progetto grande: oltre a requisiti, analisi funzionale e documenti di chiusura, l'analisi tecnica e la strategia di test. Non chiede lo statement architetturale (la Design Authority non è coinvolta).
   - Nella scheda **Piano** c'è un cancello solo, sulla fase «Analisi tecnica»: elenca i documenti che mancano, con il collegamento a ciascuno. Non c'è niente da chiedere e nessuno che firma.
   - L'autore scrive il documento e lo invia in revisione. Lo firma chi lo approva (per i requisiti di business, il project manager): una firma sola, di una persona diversa dall'autore.
   - I requisiti di business li scrive il referente di business, che usa solo il portale: li trova in **Documenti da scrivere**, li scrive con l'editor del portale e li manda in revisione da lì, senza vedere lo spazio dei documenti.
   - Approvato l'ultimo dei quattro documenti (requisiti, analisi funzionale, analisi tecnica, strategia di test), il cancello si apre da solo e lo sviluppo può partire.
6. **Il collaudo.** Un ciclo di test di tipo accettazione, collegato al progetto, con i criteri di uscita soddisfatti. Chi gestisce i test chiede l'accettazione; il referente di business la trova in **Da decidere** nel portale, apre il riepilogo e **firma**.
7. **Il test di sicurezza.** Un pentest richiesto per l'applicazione e collegato al progetto: richiesto, in preparazione (si spunta la lista di preparazione), in esecuzione, concluso con l'esito e il rapporto.
8. **Il change e il CAB.** Il rilascio è un change normale su Internet, a impatto alto: il rischio calcolato è **alto**. Senza autorizzazione il gate di produzione è rosso («Il change non è ancora autorizzato»). Chiesta l'autorizzazione, il rischio alto va al CAB e il punto compare già all'ordine del giorno della seduta, con la dicitura «attende la decisione dell'organo». Il CAB si riunisce e approva.
9. **Il gate è verde e il rilascio.** Con il change autorizzato, i requisiti a posto, la versione analizzata e senza vulnerabilità critiche, alte o medie, la finestra del change in corso, l'UAT firmato e il pentest concluso, il gate passa. Il rilascio in produzione porta il change in **osservazione**; si registrano le verifiche dopo il rilascio.

## Percorso 2: il correttivo

Una correzione al calcolo di un'applicazione: percorso corto.

1. Si crea il progetto con il modello di piano **«correttiva»** e si imposta la metodologia **«Correttiva»**. Il progetto passa alla variante **Progetto correttivo** del processo e si apre la valutazione di sicurezza. Se il progetto era nato nel processo standard, i questionari aperti alla nascita che il correttivo non chiede (dimensione, Design Authority) e che non sono ancora conclusi si chiudono da soli come «non più necessari», con una motivazione automatica, l'attività sul progetto e la traccia nell'audit; quelli già conclusi restano.
2. Il piano ha quattro fasi (Analisi, Correzione, Test, Rilascio) e nessun cancello.
3. I documenti richiesti sono **due**: esito dei test di regressione e note di rilascio. Nessuno dei due ha una firma, ma senza di loro la correzione non si chiude. Non servono i requisiti di business né gli altri documenti del grande (se il progetto aveva già il piano della metodologia di partenza, quei documenti diventano «Non più richiesto» e la pagina resta).
4. **Il modello di change standard.** I due modelli d'esempio nascono in bozza. Si chiede l'approvazione di «Modifica di un parametro di configurazione»: la seduta del CAB ha il modello all'ordine del giorno e il comitato lo approva. Da quel momento il modello vale.
5. **Il change del correttivo.** Un change standard su un parametro di configurazione che segue il modello, nella serata prevista (martedì o giovedì, dalle 18 alle 23), **si autorizza da solo**: nessuna richiesta di approvazione e nessun punto nella seduta successiva del CAB.

Attenzione: i due modelli d'esempio coprono la configurazione («Modifica di un parametro di configurazione») e l'aggiornamento di sicurezza su un'applicazione non critica («Rinnovo di un certificato»). Un correttivo che cambia codice è un'altra cosa: se ne volete uno anche per quello, scrivete un modello con la condizione che vi serve.

## Percorso 3: la CVE critica in produzione

1. Il rapporto della pipeline mette una **CVE critica** sulla versione in produzione. Compare nell'elenco delle vulnerabilità con la sua scadenza (30 giorni).
2. Il **change d'emergenza** per la correzione: l'autorizzazione va al **CAB ristretto**, che decide subito, senza aspettare la seduta.
3. La versione di correzione porta ancora la critica: il **gate di produzione è rosso**, per la vulnerabilità e solo per quella. Il change è autorizzato e la finestra non si applica all'emergenza.
4. La regola dell'UAT non vale per il change d'emergenza, quindi non serve aspettare la firma del business: la pipeline ricostruisce la versione con la libreria corretta. Il gate diventa **verde**.
5. Il rilascio porta il change in osservazione.
6. **Revisione a posteriori.** Nella seduta ordinaria del CAB dopo l'emergenza, il change entra all'ordine del giorno nel gruppo «Revisioni a posteriori»: il CAB conferma o no la decisione presa dal comitato ristretto.

## Cosa si spegne e come

Il modello è un punto di partenza. Ogni semplificazione è un'opzione, e riguarda solo la vostra organizzazione.

| Cosa | Dove | Come |
|---|---|---|
| Cancello del piano documentale | Configurazione, Piano documentale | Modalità del cancello «avvisa» invece di «blocca»; oppure togliete le righe che non vi servono |
| Cancello di una fase | Scheda Piano del progetto, «Gestisci» sulla fase | Spegnete «Serve un'approvazione per passare alla fase successiva» |
| Cancello senza firma e change del progetto | Configurazione, Chi approva | Una o più firme, di ruoli o organi, anche diverse secondo la dimensione |
| Una regola del gate | Configurazione, Gate (ambiente «production») | Accesa o spenta, «blocca» o «avvisa»; la finestra e il blocco di fine anno si cambiano o si tolgono. Per fermare anche l'emergenza nel blocco, spegnete «le emergenze ignorano i blocchi» |
| Le vulnerabilità medie | stessa pagina | Nella regola «Versione analizzata e senza vulnerabilità critiche, alte o medie» la gravità minima si alza ad «alta»; per contare solo quelle con correzione disponibile si attiva «solo quelle con una correzione» sulla regola |
| UAT e test di sicurezza al gate | stessa pagina | Spegnete le regole «UAT firmato» e «Test di sicurezza fatto», o cambiatene la condizione |
| Questionari | Configurazione, Valutazioni | Un tipo di valutazione si archivia; l'obbligatorietà si cambia; le regole di apertura stanno in Configurazione, Processi |
| La variante correttiva | Configurazione, Processi | Archiviate il processo «Progetto correttivo», o cambiatene la condizione |
| Tempi di correzione | Configurazione, Vulnerabilità | Giorni per gravità e criticità, durata massima delle eccezioni |
| Classi di deroga | Configurazione, Deroghe ed eccezioni | Durata, rinnovi, preavviso e organo che decide |
| Modelli di change standard | Configurazione, Change, Modelli standard | Non approvando nessun modello, ogni change passa dal responsabile o dal CAB |
| Un processo modificato dal modello | Inizia da qui, «Che cosa ha portato» | Si ripristina la versione di partenza con l'anteprima della differenza |

## Come importare i propri questionari e il proprio catalogo

I contenuti d'esempio stanno negli stessi formati JSON che l'interfaccia già importa ed esporta. Il percorso consigliato: **esportate l'esempio, modificatelo, importatelo** con le vostre chiavi.

- **Questionari e tipi di valutazione** (formato `regia.reviews/v1`): con l'API: `GET /api/v1/review-config/export` e `POST /api/v1/review-config/import?publish=true`. Un tipo di valutazione ha un team, un questionario, gli esiti e i campi che l'esito scrive sul progetto.
- **Catalogo dei requisiti** (formato `regia.requirements/v1`): con l'API: `GET /api/v1/requirement-config/export` e `POST /api/v1/requirement-config/import?publish=true`. Ogni voce ha dominio, metodo di verifica, team verificatore e fonte; le baseline dicono quali voci valgono per quali applicazioni. Un importatore da CSV per il catalogo non c'è ancora: si parte dal JSON.
- **Campi** (formato `regia.fields/v1`): Configurazione, Campi. API: `GET /api/v1/fields/export` e `POST /api/v1/fields/import`. Anche i campi calcolati (la classe di sicurezza, i giorni di test) viaggiano così.
- **Piano documentale** (formato `regia.document-plan/v1`): Configurazione, Piano documentale, «Esporta» e «Importa». Ogni riga ha condizione, fase, autore, approvatore e fonte (nel modello: «Scelta del modello»).
- **Processi** (formato `regia.process/v1`): Configurazione, Processi, «Importa da JSON».
- **Applicazioni, team e criticità**: CSV, da Configurazione, Applicazioni (colonne codice, nome, team, criticità).

I contenuti d'esempio non vanno cancellati: quando avete i vostri, **archiviateli**. Riapplicare il modello non li ricrea se la chiave c'è già.

## Dove guardare per l'aderenza

- Valutazioni e questionari: [Valutazioni](assessments.md).
- Progetti, piano, cancelli e documenti: [capitolo 4 della guida](guide/04-projects.md) e [Valutazioni nel progetto](development/project-assessments.md).
- Change, modelli standard e CAB: [Il change di esercizio](change.md) e [Modelli di change standard e CAB](change-models.md).
- Rilasci, gate e sicurezza: [Rilasci](releases.md), [Vulnerabilità](vulnerabilities.md) e [DevSecOps](devsecops.md).
- Test e accettazione: [Gestione dei test](test-management.md) e [Test di sicurezza](security-testing.md).
- Deroghe, eccezioni e scadenze: [Deroghe ed eccezioni](waivers.md).
- Numeri e soglie: [Indicatori](indicators.md).
- Cosa il modello ha creato e cosa è cambiato: Inizia da qui, «Che cosa ha portato».
