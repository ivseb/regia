// Sedute dei comitati: il contesto di un punto per chi decide, gli avvisi di conflitto e la conferma del verbale. Chiavi «governance.sedute.».
import type { Source } from "../types";

export default {
  "governance.sedute.prior.title": "Decisioni già prese su questa richiesta",
  "governance.sedute.prior.by": "da {name}",
  "governance.sedute.prior.conditions": "Condizioni: {text}",
  "governance.sedute.prior.note": "Nota: {text}",
  "governance.sedute.budget.total": "Budget in decisione: {amount}",
  "governance.sedute.budget.version": "versione {version} · {year}",
  "governance.sedute.budget.room": "Disponibile nell'area {area}: {available} su {allocated} stanziati",
  "governance.sedute.budget.roomNoName": "Disponibile nell'area: {available} su {allocated} stanziati",
  "governance.sedute.budget.exceeds": "Il budget supera il disponibile dell'area di {amount}.",
  "governance.sedute.budget.noNode": "Questo budget non attinge da nessuna area: non c'è uno stanziamento collegato.",
  "governance.sedute.conflict.title": "Possibile conflitto d'interesse",
  "governance.sedute.conflict.line": "{name} è {role} di questa richiesta",
  "governance.sedute.conflict.chair": "{name} è {role} di questa richiesta e presiede il comitato",
  "governance.sedute.conflict.summary":
    "Possibile conflitto d'interesse su {count} punti: sotto ogni punto c'è chi è coinvolto.",
  "governance.sedute.conflict.compact": "{name} ({role})",
  "governance.sedute.conflict.compactChair": "{name} ({role}, presiede il comitato)",
  "governance.sedute.conflict.advice":
    "Chi ha questo ruolo farebbe bene ad astenersi dalla decisione. Nessun blocco: decide il comitato.",
  "governance.sedute.conflict.confirmText": "{names}: ruolo sulla richiesta. Vuoi registrare comunque la decisione?",
  "governance.sedute.conflict.confirm": "Registra comunque",
  "governance.sedute.conflict.back": "Torna indietro",
  "governance.sedute.minutes.confirmTitle": "Approvare il verbale?",
  "governance.sedute.minutes.confirmText":
    "Dopo l'approvazione il verbale non si modifica più: resta com'è, con la sua impronta SHA-256 per verificarlo. Se qualcosa non torna, correggilo prima.",
  "governance.sedute.minutes.confirm": "Sì, approva il verbale",
  "governance.sedute.minutes.back": "Torna al verbale",
} satisfies Source;
