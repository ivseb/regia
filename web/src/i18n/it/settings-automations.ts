// Configurazione → Automazioni: impostazioni dell'organizzazione e registro delle esecuzioni
// delle regole dei processi (pages/processes/Automations.tsx). Vedi docs/automations.md.
import type { Source } from "../types";

export default {
  "settings.automazioni.titolo": "Automazioni",
  "settings.automazioni.processes": "Processi",
  "settings.automazioni.intro":
    "Le regole dei processi («Quando… allora…») lavorano da sole: qui vedi ogni volta che una regola è scattata su un elemento e com'è andata, e decidi quando girano le regole a tempo e periodiche. Le regole si scrivono nei processi.",
  "settings.automazioni.impostazioni": "Impostazioni",
  "settings.automazioni.turnedOn": "Regole a tempo e periodiche accese",
  "settings.automazioni.onHelp":
    "Riguarda le regole su una data («mancano 30 giorni alla scadenza») e quelle di ogni giorno o di ogni settimana. Le regole sugli eventi (un elemento nasce, cambia fase o cambia un campo) girano sempre.",
  "settings.automazioni.suspended_many":
    "Sospese: le regole a tempo e periodiche non girano. Alla riaccensione recuperano le occorrenze degli ultimi 7 giorni, non quelle più vecchie.",
  "settings.automazioni.ora": "Ora del giro giornaliero",
  "settings.automazioni.ceiling": "Esecuzioni al massimo per giro",
  "settings.automazioni.timeHelp":
    "Le occorrenze del giorno scattano dal primo giro dopo quest'ora, nel fuso dell'organizzazione. Il lavoratore passa ogni 15 minuti: oltre il tetto, il resto va al giro dopo senza perdere nulla.",
  "settings.automazioni.salva": "Salva le impostazioni",
  "settings.automazioni.saved": "Impostazioni salvate.",
  "settings.automazioni.executions": "Esecuzioni",
  "settings.automazioni.filtri": "Filtri delle esecuzioni",
  "settings.automazioni.outcomeFilter": "Esito",
  "settings.automazioni.processFilter": "Processo",
  "settings.automazioni.periodFilter": "Periodo",
  "settings.automazioni.tutti": "Tutti",
  "settings.automazioni.filtro.problems": "Da guardare (non applicate ed errori)",
  "settings.automazioni.filtro.applied": "Applicate",
  "settings.automazioni.filtro.not_applied": "Non applicate",
  "settings.automazioni.filtro.error": "Errori",
  "settings.automazioni.periodo": { one: "Ultimo giorno", other: "Ultimi {count} giorni" },
  "settings.automazioni.periodAlways": "Sempre",
  "settings.automazioni.vuoto": "Nessuna esecuzione con questi filtri.",
  "settings.automazioni.altre": "Mostra altre esecuzioni",
  "settings.automazioni.esito.applied": "Applicata",
  "settings.automazioni.esito.not_applied": "Non applicata",
  "settings.automazioni.esito.error": "Errore",
  "settings.automazioni.giro": "giro a tempo",
  "settings.automazioni.causedBy": "causata da {name}",
  "settings.automazioni.quando": "quando {event}",
  "settings.automazioni.occurrence": "occorrenza del {date}",
  "settings.automazioni.linkPrima":
    "Le esecuzioni delle regole, con il loro esito, e le impostazioni dei giri a tempo stanno in",
  "settings.automazioni.link": "Automazioni",
} satisfies Source;
