// Gate di rilascio, regola «Finestra di rilascio»: finestra del change, emergenze e blocchi condivisi (pages/devsecops/GateConfig.tsx, WindowFields).
import type { Source } from "../types";

export default {
  "gate.window.sharedBlackouts": "I blocchi validi per più ambienti si gestiscono dal calendario dei change.",
  "gate.window.openCalendar": "Apri il calendario",
  "gate.window.changeLegend": "Change autorizzati",
  "gate.window.useChangeWindow":
    "Un change autorizzato può rilasciare nella sua finestra, anche fuori da giorni e ore sopra, e non fuori dalla sua finestra",
  "gate.window.emergencyWindow": "Un change di emergenza autorizzato può rilasciare a qualsiasi ora",
  "gate.window.emergencyBlackout": "Un change di emergenza autorizzato può rilasciare anche in un blocco",
  "gate.window.changeHelp":
    "La finestra di un change è quella che il responsabile ha indicato nel change. Un change standard senza finestra propria segue quella del suo modello, se il modello ne ha una. I blocchi restano più forti della finestra, salvo per le emergenze se lo consenti qui.",
} satisfies Source;
