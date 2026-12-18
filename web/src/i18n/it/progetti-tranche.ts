// Budget a tranche: il budget approvato di un progetto lo sblocca a mano, un importo alla volta, chi governa il
// budget. Il blocco «Budget sbloccato» nella scheda dei work package, la scelta in Configurazione → Progetti e
// lo sbloccato accanto al budget approvato.
import type { Source } from "../types";

export default {
  "progetti.tranche.title": "Budget sbloccato",
  "progetti.tranche.summary": "Sbloccati {unlocked} su {approved} di budget approvato.",
  "progetti.tranche.assigned": "Quote assegnate alle parti: {assigned}. Restano da assegnare {room}.",
  "progetti.tranche.assignedOver":
    "Le quote assegnate alle parti ({assigned}) superano lo sbloccato: restano come sono, ma non si alzano finché non si sblocca un'altra tranche.",
  "progetti.tranche.allUnlocked": "Il budget approvato è tutto sbloccato.",
  "progetti.tranche.none": "Nessuna tranche sbloccata: finché non ce n'è una, le parti non possono ricevere quote.",
  "progetti.tranche.who": "Le tranche le sblocca chi governa il budget, quando lo decide.",
  "progetti.tranche.list": "Tranche sbloccate",
  "progetti.tranche.col.date": "Data",
  "progetti.tranche.col.amount": "Importo",
  "progetti.tranche.col.by": "Chi",
  "progetti.tranche.col.note": "Nota",
  "progetti.tranche.form.title": "Sblocca una tranche",
  "progetti.tranche.form.amount": "Importo",
  "progetti.tranche.form.note": "Nota",
  "progetti.tranche.form.noteHelp": "Perché adesso: resta scritta accanto alla tranche.",
  "progetti.tranche.form.room": "Restano da sbloccare {room}.",
  "progetti.tranche.form.submit": "Sblocca",
  "progetti.tranche.form.done": "Tranche sbloccata.",
  "progetti.tranche.sumUnlocked":
    "Quote assegnate: {assigned} su {unlocked} di budget sbloccato ({approved} approvati).",
  "progetti.tranche.budgetHelp": "La assegna chi coordina il progetto, dentro il budget sbloccato.",
  "progetti.tranche.overview.unlocked": "di cui sbloccati {amount}",
  "progetti.tranche.setting.label": "Budget a tranche",
  "progetti.tranche.setting.help":
    "Il budget approvato di un progetto non è tutto disponibile dall'inizio: chi governa il budget lo sblocca un importo alla volta, quando lo decide, e le quote delle parti stanno dentro ciò che è sbloccato. Spenta, tutto il budget approvato è disponibile da subito.",
} satisfies Source;
