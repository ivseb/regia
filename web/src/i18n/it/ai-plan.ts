import type { Source } from "../types";

export default {
  "ai.feature.plan": "Pianificazione di progetto",
  "ai.feature.plan.d": "Propone voci, stime e dipendenze del piano e suggerisce come recuperare un ritardo.",
  "ai.plan.off": "Disattivata per questa organizzazione",
  "ai.plan.title": "Proponi piano",
  "ai.plan.delay": "Simula ritardo",
  "ai.plan.delayHelp":
    "Scegli una voce per vedere come slittano le dipendenze. Puoi provare altri ritardi senza salvare.",
  "ai.plan.help":
    "Parti dal progetto e dall’ultima versione del BR. Rivedi le proposte e confronta le date prima di confermare.",
  "ai.plan.parent": "Dove aggiungere il lavoro",
  "ai.plan.root": "Nuovi WP a cascata e milestone",
  "ai.plan.phase": "Fase delle nuove voci",
  "ai.plan.none": "Senza fase",
  "ai.plan.from": "Prima data utile",
  "ai.plan.goal": "Obiettivo e vincoli, facoltativi",
  "ai.plan.send":
    "Autorizzo l’invio al modello dell’organizzazione di obiettivo, sintesi, requisiti e dati di pianificazione visibili. Le stime sono indicative.",
  "ai.plan.generate": "Genera proposta",
  "ai.plan.recover": "Suggerisci come recuperare",
  "ai.plan.voice": "Voce da spostare",
  "ai.plan.days": "Ritardo in giorni lavorativi",
  "ai.plan.wait": "Il modello sta elaborando il piano",
  "ai.plan.timeout": "Tempo scaduto. Il piano è invariato. Puoi riprovare.",
  "ai.plan.cancel": "Annulla generazione",
  "ai.plan.edit": "Rivedi le voci",
  "ai.plan.item": "Titolo",
  "ai.plan.effort": "Giorni persona",
  "ai.plan.deps": "Inizia dopo",
  "ai.plan.independent": "Nessun vincolo",
  "ai.plan.remove": "Rimuovi",
  "ai.plan.milestone": "Milestone",
  "ai.plan.check": "Calcola anteprima",
  "ai.plan.compare": "Confronto con il piano attuale",
  "ai.plan.old": "Attuale",
  "ai.plan.new": "Proposta",
  "ai.plan.finish": "Fine prevista",
  "ai.plan.target": "Scadenza",
  "ai.plan.late": "Oltre la scadenza di {n} giorni lavorativi.",
  "ai.plan.outside": "Alcune date escono dalla finestra del WP. Controlla la pianificazione prima di procedere.",
  "ai.plan.overlap": "Sovrapposizione con altre attività del WP. Verifica la disponibilità del team.",
  "ai.plan.capacity": "Capacità nominale del team di {n} giorni a settimana. Verifica assenze e altri impegni.",
  "ai.plan.fallback": "Stima con una persona a tempo pieno. Verifica la capacità effettiva del team.",
  "ai.plan.confirm": "Conferma e applica al piano",
  "ai.plan.baseline":
    "La baseline approvata resta invariata. Superare le tolleranze può aprire una richiesta di modifica.",
  "ai.plan.saved": "Piano aggiornato. Controlla le nuove date nel Gantt.",
  "ai.plan.close": "Chiudi",
  "ai.plan.unavailable": "Budget AI esaurito per questo mese.",
  "ai.live.running": "AI al lavoro",
  "ai.live.queued": {
    one: "In coda: c’è una richiesta prima della tua",
    other: "In coda: ci sono {count} richieste prima della tua",
  },
  "ai.live.next": "In coda: tocca a te appena il modello si libera",
  "ai.live.background": "Analisi AI in corso",
  "ai.live.hint": "Funzione di intelligenza artificiale",
  "ai.live.guide": "Dove usare l’AI",
  "ai.live.explain":
    "Il simbolo indica le funzioni AI. Prima di applicare una proposta puoi controllarla. Le opzioni disponibili dipendono dai permessi e dalle impostazioni dell’organizzazione.",
  "ai.live.demand": "Nelle richieste puoi partire da un documento. Nella scheda Analisi trovi le proposte di impatto.",
  "ai.live.projects":
    "Importa un BR da Nuovo progetto. Nel Piano genera attività o simula uno slittamento. In Documenti aggiungi una revisione.",
  "ai.live.work":
    "Apri un’epic per proporre story. In una story apri Test per i casi di prova. Nei cicli proponi la regressione.",
  "ai.live.grc":
    "Nelle valutazioni proponi risposte. In controlli ed evidenze puoi verificare i collegamenti mancanti.",
  "ai.live.cards":
    "Nella scheda di un elemento puoi riassumere, cercare cosa manca per decidere e preparare una bozza.",
  "ai.live.wiki": "Dal profilo puoi attivare gli appunti della wiki personale.",
} satisfies Source;
