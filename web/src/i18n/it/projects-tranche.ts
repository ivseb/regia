// Budget a tranche: il budget approvato di un progetto lo sblocca a mano, un importo alla volta, chi governa il
// budget. Il blocco «Budget sbloccato» nella scheda dei work package, la scelta in Configurazione → Progetti e
// lo sbloccato accanto al budget approvato.
import type { Source } from "../types";

export default {
  "projects.tranche.title": "Budget sbloccato",
  "projects.tranche.summary": "Sbloccati {unlocked} su {approved} di budget approvato.",
  "projects.tranche.assigned": "Quote assegnate alle parti: {assigned}. Restano da assegnare {room}.",
  "projects.tranche.assignedOver":
    "Le quote assegnate alle parti ({assigned}) superano lo sbloccato: restano come sono, ma non si alzano finché non si sblocca un'altra tranche.",
  "projects.tranche.allUnlocked": "Il budget approvato è tutto sbloccato.",
  "projects.tranche.none": "Nessuna tranche sbloccata: finché non ce n'è una, le parti non possono ricevere quote.",
  "projects.tranche.who": "Le tranche le sblocca chi governa il budget, quando lo decide.",
  "projects.tranche.calendar":
    "I soldi arrivano a rate: si vedono e si sbloccano in «Soldi del progetto», nella panoramica.",
  "projects.tranche.list": "Tranche sbloccate",
  "projects.tranche.col.date": "Data",
  "projects.tranche.col.amount": "Importo",
  "projects.tranche.col.by": "Chi",
  "projects.tranche.col.note": "Nota",
  "projects.tranche.form.title": "Sblocca una tranche",
  "projects.tranche.form.amount": "Importo",
  "projects.tranche.form.note": "Nota",
  "projects.tranche.form.noteHelp": "Perché adesso: resta scritta accanto alla tranche.",
  "projects.tranche.form.room": "Restano da sbloccare {room}.",
  "projects.tranche.form.submit": "Sblocca",
  "projects.tranche.form.done": "Tranche sbloccata.",
  "projects.tranche.sumUnlocked":
    "Quote assegnate: {assigned} su {unlocked} di budget sbloccato ({approved} approvati).",
  "projects.tranche.budgetHelp": "La assegna chi coordina il progetto, dentro il budget sbloccato.",
  "projects.tranche.overview.unlocked": "di cui sbloccati {amount}",
  "projects.tranche.setting.label": "Budget a tranche",
  "projects.tranche.setting.help":
    "Il budget approvato di un progetto non è tutto disponibile dall'inizio: chi governa il budget lo sblocca un importo alla volta, quando lo decide, e le quote delle parti stanno dentro ciò che è sbloccato. Spenta, tutto il budget approvato è disponibile da subito.",
} satisfies Source;
