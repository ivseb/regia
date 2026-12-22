// Spiegazione dei termini (web/src/components/help.tsx): una frase semplice per ogni parola del lessico del prodotto.
// Le chiavi iniziano con «help.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "help.hint": "Spiegazione del termine «{term}»",
  "help.close": "Chiudi la spiegazione",

  "help.term.richiesta":
    "Una richiesta è ciò che qualcuno chiede all'organizzazione: un progetto, un cambiamento, una spesa. Segue un processo fino alla decisione.",
  "help.term.fase":
    "Una fase è un tratto del processo: la richiesta è sempre in una sola fase, e per passare alla successiva servono alcune condizioni.",
  "help.term.valutazione":
    "Una valutazione (o parere) è un questionario che un team competente compila o esamina per dire se la richiesta va bene dal suo punto di vista: sicurezza, architettura, privacy.",
  "help.term.impatto":
    "Un impatto è l'effetto della richiesta su un'applicazione e sul team che la gestisce. Ogni team coinvolto ne riceve uno.",
  "help.term.epic":
    "Un epic è il lavoro che un team apre nel proprio spazio quando accetta un impatto. Raccoglie le story che lo realizzano.",
  "help.term.story":
    "Una story è un pezzo di lavoro piccolo e concreto dentro un epic. Quando si chiudono tutte, l'epic è finito.",
  "help.term.approvazione":
    "Un'approvazione è la decisione di una persona o di un organo (sì, no, con condizioni) richiesta per entrare in una fase.",
  "help.term.regola":
    "Una regola fa succedere qualcosa da sola quando la richiesta entra in una fase, per esempio aprire un parere o assegnare un ruolo. Si configura nel processo.",
  "help.term.processo":
    "Il processo è il percorso che una richiesta segue: le fasi, i passaggi consentiti, chi li può fare e le regole che scattano.",
  "help.term.versione":
    "Ogni modifica al processo crea una nuova versione. Le richieste già avviate restano sulla versione con cui sono partite.",
  "help.term.progetto":
    "Il progetto è il piano di una richiesta approvata: fasi, date, persone e work package. Lo guida il project manager.",
  "help.term.workpackage":
    "Un work package è un pezzo del progetto affidato a un team o a un fornitore, con date e stima. Se lo fa un team, diventa un epic nel suo spazio.",
  "help.term.spazio":
    "Uno spazio è il posto di lavoro di un team: lì stanno i suoi epic, le story, la board e gli sprint.",
  "help.term.ciclo":
    "Un ciclo di test è un giro di prove su un'applicazione, una versione e un ambiente: chi esegue quali casi e con che esito.",
  "help.term.gate":
    "Un gate è un controllo che dice se si può andare avanti: il cancello di una fase del progetto o il gate prima della produzione.",
  "help.term.change":
    "Il change è la modifica alla produzione autorizzata, con il suo numero (per esempio in ServiceNow). Raccoglie i rilasci che la realizzano.",
  "help.term.rilascio":
    "Un rilascio è una versione di un servizio, con le story e i bug che contiene. Può essere solo pubblicata o già installata in un ambiente: lo dicono i deploy.",
  "help.term.certificazione":
    "La certificazione è il documento con le prove di un change: cosa è stato rilasciato, i test, i controlli di sicurezza e il gate.",
  "help.term.baseline":
    "La baseline è il piano approvato, fissato a una certa data: da lì si misura quanto le date e i costi si spostano.",
  "help.term.sal":
    "Un SAL (stato di avanzamento lavori) è la dichiarazione del fornitore di quanto ha fatto: chi decide sul progetto lo accetta o lo respinge, e da lì si paga.",

  "help.more": "Come si collegano le cose (documentazione)",
  "help.name.richiesta": "Richiesta",
  "help.name.fase": "Fase",
  "help.name.valutazione": "Valutazione",
  "help.name.impatto": "Impatto",
  "help.name.epic": "Epic",
  "help.name.story": "Story",
  "help.name.approvazione": "Approvazione",
  "help.name.regola": "Regola",
  "help.name.processo": "Processo",
  "help.name.versione": "Versione",
  "help.name.progetto": "Progetto",
  "help.name.workpackage": "Work package",
  "help.name.spazio": "Spazio",
  "help.name.ciclo": "Ciclo di test",
  "help.name.gate": "Gate",
  "help.name.change": "Change",
  "help.name.rilascio": "Rilascio",
  "help.name.certificazione": "Certificazione",
  "help.name.baseline": "Baseline",
  "help.name.sal": "SAL",
} satisfies Source;
