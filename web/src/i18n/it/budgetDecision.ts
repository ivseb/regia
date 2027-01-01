// Le righe del budget per chi lo decide: BudgetInDecision.tsx.
import type { Source } from "../types";

export default {
  "budgetDecision.show": "Vedi le righe del budget",
  "budgetDecision.hide": "Nascondi le righe del budget",
  "budgetDecision.caption": "Righe del budget, versione {version}",
  "budgetDecision.category": "Voce",
  "budgetDecision.period": "Mese",
  "budgetDecision.amount": "Importo",
  "budgetDecision.total": "Totale",
  "budgetDecision.vsPrevious": "Rispetto alla versione {version}: da {before} a {after}",
  "budgetDecision.change": "{category}: da {before} a {after}",
  "budgetDecision.noChanges": "Le voci sono le stesse della versione precedente.",
  "budgetDecision.first": "È la prima versione del budget di questa richiesta per l'esercizio.",
  "budgetDecision.fromTo": "Il budget passa da {before} a {after}.",
  "budgetDecision.more": "{amount} in più.",
  "budgetDecision.why": "Perché: {note}",
  "budgetDecision.spent": "Già spesi {spent}.",
  "budgetDecision.spentOrdered": "Già spesi {spent} e ordinati {ordered}.",
  "budgetDecision.otherEstimate": "{who} propone un'altra stima: {amount}",
  "budgetDecision.notEnough": "{who} dice che questi soldi non bastano: la stima resta {amount}",
  "budgetDecision.declined": "{who} ha tenuto la stima di prima: «{reason}»",
  "budgetDecision.payerHas": "In «{payer}» ci sono: {free} liberi, qui ne servono {need}.",
  "budgetDecision.payerCrowded": "Altri budget in attesa chiedono {amount}: non ci stanno tutti.",
  "budgetDecision.payerShort": "In «{payer}» mancano {amount}: il budget non si può approvare finché non ci sono.",
  "budgetDecision.note": "Nota di chi l'ha preparato: {note}",
} satisfies Source;
