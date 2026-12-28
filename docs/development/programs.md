# Programmi e collaudo

Un’organizzazione resta il confine dei dati. Un programma è un’unità dell’organigramma con scadenza: riunisce persone, richieste e progetti già presenti. Un progetto assegnato a due programmi conserva una sola chiave. Il team continua a organizzare backlog, board e sprint nel suo spazio.

## Configurare un primo programma

1. Aprire **Configura i programmi** e scegliere un nome, per esempio Digital Channel, e un responsabile.
2. Scegliere cosa vedono gli altri. **Nessun contenuto** limita la lettura alle persone autorizzate. **Solo la sintesi pubblicata** permette ai colleghi di consultare un testo scritto appositamente. **Il dettaglio, se autorizzate** mantiene i controlli di lettura dell’organizzazione.
3. Collegare un’unità dell’organigramma per dare accesso in lettura. Includere le unità subordinate solo se necessario. Aggiungere persone, gruppi o team con incarico e data di fine facoltativa.
4. Associare le applicazioni ai team. Se manca un team dedicato scegliere quello di smistamento. Il team deve avere uno spazio attivo che possa accogliere il bug. La configurazione limita l’accesso alla board del team.
5. Premere **Controlla gli accessi**. Le due liste mostrano gli incarichi prima e dopo la modifica. I permessi sul singolo oggetto, le eccezioni personali e la riservatezza restano verificati quando si apre la scheda. Pubblicare con una motivazione.
6. In **Assegna richiesta o progetto** indicare la chiave e gli eventuali programmi partecipanti. Questa operazione sostituisce le partecipazioni e la sintesi precedenti. Per mostrare una sintesi servono titolo e testo. Una scheda riservata non può avere una sintesi pubblica.

## Scegliere dove lavorare

Nella testata, anche con menu compatto, sul telefono e nel portale, **Mostra il lavoro di** (il perimetro: un programma o un’unità) conserva la scelta per persona e scheda del browser. Le unità proposte sono quelle che riguardano la persona; l’elenco intero va a chi guarda tutta la società per lavoro ([permessi](access.md)). Se non c’è nulla da scegliere il selettore non compare. Il cambio aggiorna gli elenchi senza lasciare la pagina. Togliendo la scelta si ritrova anche il lavoro fuori dai programmi. In **Programmi**, la vista dell’intera organizzazione comprende anche le sintesi pubblicate.

La scelta restringe le ricerche, le richieste, i progetti, il portafoglio, le board e i backlog, la documentazione, i test, le applicazioni e gli elenchi collegati di rischi, cambiamenti e rilasci. Il filtro usa le pubblicazioni e le partecipazioni dei progetti e delle richieste, i team, gli spazi e le applicazioni del programma; per un’unità, il lavoro della sua parte di albero. Un bug condiviso segue il proprio programma anche se il team lavora per più programmi. Le applicazioni non associate e gli spazi senza collegamento restano raggiungibili togliendo il filtro.

**Da fare**, le firme in attesa, le prove assegnate, le notifiche e le riserve personali restano trasversali. La configurazione è dell’organizzazione. L’apertura diretta di una scheda continua a verificare i permessi della persona. Scegliere un programma non gli assegna il contenuto e non cambia chi può leggerlo.

## Dall’organigramma alle impostazioni

Aprire **Organigramma**, scegliere un ramo o cercare per nome, codice o responsabile. Le unità superiori permettono di risalire. Una persona apre la scheda di ruoli e gruppi. Un gruppo apre la gestione dei membri e delle autorizzazioni. **Gestisci le persone dell’unità** cambia il ruolo nella struttura. Le modifiche a unità o gruppi possono cambiare gli incarichi ereditati.

I programmi collegati riportano anche l’eventuale unità superiore da cui derivano. Per crearne una o collegarne una ancora libera, controllare l’unità proposta e confrontare gli accessi prima di pubblicare. In **Board e documentazione** si aggiungono spazi esistenti. Il collegamento conserva i permessi dello spazio.

### Incarichi

| Incarico | Uso |
|---|---|
| Lettura | Consultare il lavoro di competenza nei limiti del proprio ruolo. |
| Coordinamento | Seguire il lavoro e le anomalie, eseguire le prove assegnate. |
| Business, collaudo | Segnalare problemi, condividere prove e commenti, eseguire casi assegnati nel piano di collaudo. |
| Sviluppo | Intervenire sul backlog del team associato e sulla parte tecnica dei bug. |

Una persona può avere più incarichi. **Tutti i miei programmi** riunisce il lavoro, **Solo quelli che seguo** lo restringe ai propri incarichi sugli elementi. Le prove e le riserve personali sono visibili anche quando si seleziona un altro programma. **Tutta l’organizzazione** include anche le sintesi disponibili. Cambiare vista non modifica i diritti.

## Un’anomalia, due viste

Dalla pagina **Da fare** o dal portale aprire **I miei programmi e le anomalie**. Indicare l’applicazione, dove è successo il problema, risultato osservato e atteso, impatto, urgenza e gravità. Lo stesso bug appare nel backlog. Il team può pubblicare un aggiornamento o scrivere una nota interna. Gli allegati caricati dalla discussione condivisa sono leggibili dal pubblico di quella discussione. Gli avvisi rinviano al programma senza copiare messaggi o nomi.

**Pronta** significa che il lavoro tecnico è finito. Per chiedere una verifica, indicare versione e ambiente di distribuzione. Chi verifica può confermare, riaprire o segnalare un impedimento. Se il bug riguarda un caso di test serve una prova positiva sulla versione distribuita. Le verifiche obbligatorie devono essere tutte completate. Una modifica della priorità tecnica lascia invariata la gravità.

Nel dialogo il team può assegnarsi il bug e farlo avanzare con le stesse azioni della scheda tecnica. La conferma funzionale lascia al team la chiusura tecnica. Il passaggio a una fase conclusa richiede tutte le verifiche anche dalla board. Il trasferimento nello spazio di un altro team aggiorna la chiave e conserva la discussione.

## Preparare il collaudo dal portale

Con Gestione dei test attiva, nella configurazione del programma si può indicare chi prepara le prove di ogni applicazione. Serve anche un incarico attivo di Business, Collaudo o Coordinamento. **Controlla gli accessi** indica la delega effettiva. Chi prepara e chi firma devono essere persone diverse.

La persona delegata trova **Prepara il collaudo** nei programmi. Sceglie la consegna tra i progetti condivisi, indica versione e ambiente, scrive i passi con il risultato atteso e assegna la prova a sé o a un collega abilitato. Può riusare i propri casi per una nuova versione. Dopo il superamento chiede la firma del responsabile del programma. I piani con più programmi, condizioni o più firmatari si configurano nella gestione dei test.

## Firme e riserve

Sul ciclo nativo di accettazione indicare progetto, applicazione e versione. In **Piano di collaudo** scegliere i programmi, i firmatari e i cicli della stessa consegna. Per più firme sullo stesso ciclo scegliere quel ciclo sulle righe interessate. Una riga obbligatoria ancora da pianificare blocca il rilascio. Una firma finale di una persona o di un organo segue le firme obbligatorie. Chi esegue ritrova le prove assegnate sul portale.

I requisiti obbligatori richiedono almeno un caso eseguito. Un esito fallito resta tale anche se si accetta il difetto con riserva. Con durata massima zero le riserve sono disattivate. Altrimenti, per un difetto medio o basso, indicare ragione, soluzione temporanea, responsabile, verificatore, scadenza e versione. Una proroga richiede una nuova decisione. Il verbale di ciascuna richiesta conserva la fotografia sottoposta alla firma.

Il rilascio controlla le firme, le scadenze e la copertura di ogni piano applicabile. Una firma più recente non colma un obbligo mancante. Gli altri controlli di rilascio restano indipendenti. Le riserve firmate si ritrovano nella pagina dei programmi, nella scheda di produzione dell’applicazione e in **Scadenze**. Per scioglierle servono risoluzione, prova e conferma del verificatore.

Un parere facoltativo può restare da pianificare oppure avere un ciclo distinto da quello delle firme obbligatorie. In questo modo una firma non viene attribuita a chi non è stato chiamato a decidere.

Il preavviso delle riserve è configurabile in giorni per piano. Il valore iniziale è sette, zero esclude il preavviso. Responsabile e verificatore ricevono un avviso prima della scadenza, uno alla scadenza e uno in caso di ritardo. In caso di ritardo viene coinvolto anche il responsabile del programma. Il controllo orario conserva il livello raggiunto e riparte da zero se la riserva viene rinnovata.

Gli avvisi su bug, prove assegnate e riserve vengono ricontrollati anche per il conteggio e prima di preparare la posta. I riferimenti interni per questo controllo restano sul server. La pagina dei programmi rilegge incarichi e contenuti quando riacquista il fuoco e ogni minuto mentre è visibile. Ogni comando e scaricamento verifica subito i diritti correnti.

## Punti di integrazione

- `internal/modules/programs` gestisce configurazione, anteprima in una transazione annullata, visibilità delle sintesi e dialogo sul bug. Il server restituisce le azioni ammesse.
- `internal/modules/testmgmt` riusa casi, esecuzioni e approvazioni. Le verifiche sulla decisione usano il perimetro di lettura di chi ha presentato i risultati, in un punto di ripristino separato.
- `acceptance_gaps` e `acceptance_uncovered` sono condivise dai fatti di progetto e dal controllo di rilascio. I cicli privi di piano conservano il percorso di firma semplice.
- Le prove mirate sono in `internal/itest/projects_programs_test.go` e `web/e2e/programs/programs.spec.ts`. Le prove browser usano un’organizzazione temporanea.
