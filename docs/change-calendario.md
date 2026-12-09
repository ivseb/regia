# Calendario dei change

Il calendario dei change dice **quando** si fanno i change e **cosa si mette di traverso**. Lo usa chi autorizza i change e chi decide quando rilasciare.

## Dove si trova

Dalla pagina **/change/calendario** (DevSecOps → Calendario dei change). Chiunque può leggerlo. I blocchi dei rilasci li cambia solo chi configura il gate di rilascio; gli altri vedono l'elenco e un avviso.

## Cosa mostra

Un mese alla volta, con le frecce per spostarsi. Da tablet in su è una griglia; sul telefono è un elenco per data.

- **I change**, nei giorni della loro finestra, con il colore della classe: verde standard, blu normale, rosso emergenza. Un clic apre il change.
- **I blocchi dei rilasci**, come una fascia colorata sui giorni coperti, con il motivo.
- **Le sedute del CAB e del CAB ristretto**, con l'ora e il nome dell'organo. Un clic apre la seduta. Le sedute annullate non compaiono.
- **I conflitti**, segnati con un punto esclamativo sul change e spiegati nella sezione sotto il calendario.

## I conflitti

| Conflitto | Quando compare |
| --- | --- |
| In un blocco | La finestra del change tocca un giorno di blocco. |
| Sovrapposti | Due change sulla stessa applicazione hanno finestre che si sovrappongono. |
| Senza seduta | Un change normale non ancora autorizzato non ha una seduta del CAB prima della sua finestra (né una seduta in cui sia già all'ordine del giorno). |

I change chiusi, respinti, annullati o già consegnati all'esercizio non contano.

## I blocchi dei rilasci

Un blocco è un periodo in cui il gate di rilascio non lascia passare nessun rilascio: una chiusura contabile, un inventario, le feste. Si può dire per quali ambienti vale; senza ambienti vale per tutti.

I blocchi sono di due tipi:

- **condivisi**, validi per più ambienti: si aggiungono e si tolgono qui, dal modulo sotto il calendario;
- **della regola**: quelli scritti nella regola «Finestra di rilascio» di un ambiente, in Configurazione → Gate di rilascio. Si vedono qui, ma si cambiano là.

Il gate legge entrambi. I blocchi sono più forti della finestra del change: un change autorizzato nel suo orario non passa lo stesso se quel giorno c'è un blocco, salvo le emergenze quando la regola lo consente.

## La finestra del change nel gate

Configurazione → Gate di rilascio → regola «Finestra di rilascio» ha tre scelte per i change autorizzati:

1. **Un change autorizzato può rilasciare nella sua finestra**, anche fuori dai giorni e dalle ore della regola, e non fuori dalla sua finestra.
2. **Un change di emergenza autorizzato può rilasciare a qualsiasi ora.**
3. **Un change di emergenza autorizzato può rilasciare anche in un blocco.** Spenta in partenza.

La finestra è quella indicata nel change (inizio e fine). Un change standard senza finestra propria segue quella del suo modello standard, se il modello ne ha una.

## Le condizioni del CAB

Se il CAB autorizza un change «con condizioni», finché una condizione è aperta il gate non lascia passare il rilascio e dice quale: «Condizione del CAB aperta: rollback provato in collaudo (responsabile A. Bassi, entro 15/12/2026)». Quando la condizione è soddisfatta il gate si libera.
