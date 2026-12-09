# Modelli di change standard e CAB

Questa pagina spiega, senza gergo tecnico, come Regia decide chi autorizza un change e come il comitato che lo fa (il CAB) lavora con Regia.

## L'idea

Non tutti i change hanno bisogno di una riunione. L'aggiornamento di sicurezza che si fa ogni mese, sempre allo stesso modo, in una finestra stabilita, è un change **standard**: lo si approva una volta, come modello, e poi i change che lo rispettano si autorizzano da soli. Quelli che escono dal modello, o che sono ad alto rischio, vanno al comitato.

## Il modello standard

Un modello ha:

- una **condizione** sui dati del change, scritta a righe «campo: valore» (per esempio, la criticità dell'applicazione e il tipo di intervento). Mentre la scrivi, Regia ti dice per quanti change esistenti sarebbe vera;
- una **finestra** (giorni e orari) in cui il change può essere eseguito;
- una **scadenza**: oltre quella data il modello non vale più e serve una nuova approvazione;
- una **percentuale a campione**: quota dei change autorizzati dal modello che il CAB rivede a posteriori.

Si trova in Configurazione, Change, Modelli standard. Il modello nasce in bozza; si può modificare solo finché è bozza. Quando è pronto lo si manda al CAB: chi lo ha proposto non lo approva, lo decide un'altra persona. Una volta approvato non si cambia più: per modificarlo lo si riapre come bozza, con una motivazione, e il CAB lo approva di nuovo.

Un modello vale per i change nuovi solo se è approvato, non è scaduto e nessuno ne ha proposto la revoca. Se il change non rispetta la condizione, esce dalla finestra o il modello non vale, Regia lo dice con una frase chiara e il change segue il percorso normale.

## La revoca

Se un incidente viene collegato a un change che si era autorizzato con un modello, Regia propone la revoca del modello. Da quel momento il modello non vale più per i change nuovi; la proposta entra nell'ordine del giorno del prossimo CAB, che decide se revocarlo o mantenerlo. Se lo mantiene, il modello torna valido.

## L'ordine del giorno del CAB

Un organo può avere l'**ordine del giorno composto da Regia**. In quel caso:

- ogni passo che aspetta l'organo entra da solo nella prossima seduta;
- quando la seduta viene convocata, Regia aggiunge le proposte di revoca, le approvazioni di modelli e, se l'organo lo chiede, un campione di change autorizzati da un modello.

I punti sono raggruppati per scopo: da decidere, revisioni a posteriori, controlli a campione, per informazione, proposte di revoca. Ogni scopo ha esiti con il proprio nome, per esempio «confermata» o «non confermata» per una revisione, «conforme» o «non conforme» per un campione, «modello revocato» o «modello mantenuto» per una revoca. Approvare con condizioni resta possibile per i punti da decidere e crea le condizioni da rispettare come per qualsiasi altra approvazione.

## CAB ristretto

Accanto al CAB esiste il tipo di organo **CAB ristretto**, pensato per le emergenze: pochi membri che decidono in fretta. Quale organo autorizza quale change lo stabilisce la politica di autorizzazione, che si configura come le altre.

## Per chi sviluppa

- Tipo `change_model` (prefisso MCS), modulo `internal/modules/changemodel`. La funzione `Check` dice se un change rispetta un modello e perché no.
- Relazione `caused_by_change` tra incidente e change; il collegamento propone la revoca (`ProposeRevocation`).
- Ordine del giorno: `governance_bodies.auto_agenda` e `sample_size`; scopo del punto in `meeting_items.purpose`.
- API: `/api/v1/change-models`, `/api/v1/change-models/preview`, `/api/v1/governance/meetings/{id}/compose`.
