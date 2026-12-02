# Approvazioni

Molte cose in Regia passano da un'approvazione prima di andare avanti: una richiesta che entra in pianificazione, un budget, un trasferimento tra stanziamenti, un documento controllato, l'accettazione di un rischio, una deroga a un requisito, un'eccezione su una vulnerabilità, una deroga al gate di rilascio, il cancello di fase di un progetto. Chi deve decidere lo trova nelle sue **Approvazioni**; chi ha chiesto vede a che punto è nel percorso dell'elemento.

## Chi approva

Ogni iter di approvazione dice **chi deve approvare, in che ordine e oltre quali soglie**. Lo trovi nella pagina dell'area a cui appartiene, sempre con la stessa vista «Chi approva»:

| Cosa | Dove |
|---|---|
| Fasi di un processo (per esempio l'approvazione delle richieste) | **Processi** → apri il processo → scheda **Chi approva**. Dall'editor, il passaggio che chiede un'approvazione ha il link «Apri «Chi approva»». |
| Budget e trasferimenti | **Finanza** → **Struttura** → «Chi approva» |
| Documenti controllati | Impostazioni di uno spazio documentale → «Chi approva» (vale per tutti gli spazi) |
| Accettazione dei rischi | **Rischi** → **Configurazione** |
| Deroghe ai requisiti | **Configurazione** → **Requisiti** → **Deroghe** |
| Eccezioni sulle vulnerabilità | **Configurazione** → **Vulnerabilità** |
| Deroghe ai gate di rilascio | **Configurazione** → **Gate di rilascio** |

### Come si legge

- **Lo gestisce**: chi può modificarlo. Per il budget chi gestisce la finanza, per i rischi il risk manager, per le vulnerabilità e i gate chi cura l'architettura, per i processi chi amministra i processi; i documenti controllati solo chi amministra l'organizzazione, che può sempre tutto. Gli altri vedono le stesse regole in **sola lettura**.
- **La tabella delle soglie**: ogni riga è una soglia, per esempio «Fino a 50.000 €», «Fino a 250.000 €», «Oltre 250.000 €». Vale **la prima riga che corrisponde**: per una richiesta da 100.000 € vale «Fino a 250.000 €». Per rischi, deroghe e vulnerabilità la soglia è il livello di rischio o la gravità, non l'importo. Dove non servono soglie c'è una sola riga, «Sempre».
- **Chi approva, in ordine**: i passi uno dopo l'altro, per esempio «Sponsor → PMO → Comitato investimenti». Il passo dopo parte solo quando quello prima ha approvato. In un passo possono esserci più approvatori insieme («PMO e Finanza»): approvano tutti.
- Ogni approvatore è **una persona precisa**, **un ruolo** sull'elemento (lo sponsor di quella richiesta, il responsabile di quell'applicazione) oppure **un organo di governo** (il comitato investimenti).
- Per il budget e i trasferimenti una riga può dire «Nessuna approvazione»: sotto quella soglia non serve nessuno.
- Per i processi, sotto la tabella c'è cosa succede dopo la decisione: «Se approvata passa in «Pianificazione»», «Se respinta passa in «Respinta»», «Se rinviata passa in «Prioritizzazione»».

### Modificare

1. Premi **Modifica**. Si aprono i menu.
2. Cambia chi approva in ogni passo, **Aggiungi chi approva dopo** per un passo in più, **Aggiungi chi approva insieme** per un approvatore in parallelo, **Togli** per toglierlo.
3. **Aggiungi una soglia** inserisce una riga prima di «Oltre», con gli stessi passi dell'ultima: cambi l'importo e chi approva. **Togli** accanto alla soglia la elimina.
4. Sotto compare **Cosa cambia se pubblichi**: le differenze scritte in frasi. Se ci sono approvazioni già aperte, lo dice: **restano con le regole di prima**, le nuove regole valgono per quelle che si aprono da quando pubblichi.
5. **Pubblica** rende effettive le modifiche; **Scarta le modifiche** torna alle regole in vigore.

Regia ti ferma se qualcosa non torna: un passo senza nessuno, una soglia che non scatterebbe mai perché quelle prima coprono già i suoi valori (le soglie vanno in ordine crescente), l'ultima soglia che non copre «tutto il resto», un ruolo o un organo che non esiste più, una persona non più attiva, una fase che non c'è nel processo.

Se qualcun altro ha pubblicato mentre lavoravi, Regia non sovrascrive: ricarica la pagina e rifai la modifica.

### Le versioni

Ogni pubblicazione crea una versione nuova. **Versioni precedenti** mostra chi ha scritto ogni versione, quando, e chi l'ha sostituita. Ogni modifica finisce anche nel registro di audit, con le regole di prima e di dopo.

### Opzioni avanzate

Per chi deve incollare molte regole, **Opzioni avanzate** (chiuso) mostra i passi come testo: passi separati da «→», approvatori dello stesso passo da «+», «organo:<tipo>» per un organo e «membro:<id>» per una persona.
