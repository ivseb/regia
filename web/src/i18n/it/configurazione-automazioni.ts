// Configurazione → Automazioni: impostazioni dell'organizzazione e registro delle esecuzioni
// delle regole dei processi (pages/Automazioni.tsx). Vedi docs/automazioni.md.
import type { Source } from "../types";

export default {
  "configurazione.automazioni.titolo": "Automazioni",
  "configurazione.automazioni.processi": "Processi",
  "configurazione.automazioni.intro":
    "Le regole dei processi («Quando… allora…») lavorano da sole: qui vedi ogni volta che una regola è scattata su un elemento e com'è andata, e decidi quando girano le regole a tempo e periodiche. Le regole si scrivono nei processi.",
  "configurazione.automazioni.impostazioni": "Impostazioni",
  "configurazione.automazioni.accese": "Regole a tempo e periodiche accese",
  "configurazione.automazioni.acceseAiuto":
    "Riguarda le regole su una data («mancano 30 giorni alla scadenza») e quelle di ogni giorno o di ogni settimana. Le regole sugli eventi (un elemento nasce, cambia fase o cambia un campo) girano sempre.",
  "configurazione.automazioni.sospese":
    "Sospese: le regole a tempo e periodiche non girano. Alla riaccensione recuperano le occorrenze degli ultimi 7 giorni, non quelle più vecchie.",
  "configurazione.automazioni.ora": "Ora del giro giornaliero",
  "configurazione.automazioni.tetto": "Esecuzioni al massimo per giro",
  "configurazione.automazioni.oraAiuto":
    "Le occorrenze del giorno scattano dal primo giro dopo quest'ora, nel fuso dell'organizzazione. Il lavoratore passa ogni 15 minuti: oltre il tetto, il resto va al giro dopo senza perdere nulla.",
  "configurazione.automazioni.salva": "Salva le impostazioni",
  "configurazione.automazioni.salvate": "Impostazioni salvate.",
  "configurazione.automazioni.esecuzioni": "Esecuzioni",
  "configurazione.automazioni.filtri": "Filtri delle esecuzioni",
  "configurazione.automazioni.filtroEsito": "Esito",
  "configurazione.automazioni.filtroProcesso": "Processo",
  "configurazione.automazioni.filtroPeriodo": "Periodo",
  "configurazione.automazioni.tutti": "Tutti",
  "configurazione.automazioni.filtro.problems": "Da guardare (non applicate ed errori)",
  "configurazione.automazioni.filtro.applied": "Applicate",
  "configurazione.automazioni.filtro.not_applied": "Non applicate",
  "configurazione.automazioni.filtro.error": "Errori",
  "configurazione.automazioni.periodo": { "one": "Ultimo giorno", "other": "Ultimi {count} giorni" },
  "configurazione.automazioni.periodoSempre": "Sempre",
  "configurazione.automazioni.vuoto": "Nessuna esecuzione con questi filtri.",
  "configurazione.automazioni.altre": "Mostra altre esecuzioni",
  "configurazione.automazioni.esito.applied": "Applicata",
  "configurazione.automazioni.esito.not_applied": "Non applicata",
  "configurazione.automazioni.esito.error": "Errore",
  "configurazione.automazioni.giro": "giro a tempo",
  "configurazione.automazioni.causataDa": "causata da {name}",
  "configurazione.automazioni.quando": "quando {event}",
  "configurazione.automazioni.occorrenza": "occorrenza del {date}",
  "configurazione.automazioni.linkPrima": "Le esecuzioni delle regole, con il loro esito, e le impostazioni dei giri a tempo stanno in",
  "configurazione.automazioni.link": "Automazioni",
} satisfies Source;
