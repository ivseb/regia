// L'area che paga un budget: BudgetSource.tsx. Chiavi «budget.link.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "budget.link.label": "Area che paga",
  "budget.link.none": "Nessuna: i soldi non vengono dal budget di un'area",
  "budget.link.pick": "Scegli l'area",
  "budget.link.optionDetail": "{amount} liberi",
  "budget.link.thisElement": "Messi da parte per questo lavoro",
  "budget.link.help": "Il budget si può mandare in approvazione solo se all'area restano abbastanza soldi.",
  "budget.link.allocated": "Assegnato all'area",
  "budget.link.others": "Già preso da altri",
  "budget.link.available": "Libero",
  "budget.link.uses": "Questo budget",
  "budget.link.after": "Resterebbero",
  "budget.link.exceeds": "All'area mancano {amount}: così il budget non si può mandare in approvazione.",
  "budget.link.forecastNote": "Una previsione non prende soldi dall'area.",
  "budget.link.unlink": "Togli l'area",
  "budget.link.unlinkConfirm": "Sì, togli l'area",
  "budget.link.unlinkHelp":
    "I soldi tornano liberi per l'area. Se il reparto della richiesta ha un suo budget, per mandare questo in approvazione bisognerà scegliere di nuovo un'area.",
  "budget.link.hidden": "Un'area che non puoi vedere",
  "budget.link.hiddenHelp": "I soldi vengono da un'area che non puoi vedere: qui mancano i suoi numeri.",
  "budget.link.readOnly": "L'area che paga la sceglie la finanza.",
  "budget.link.noLink": "Nessuna area",
} satisfies Source;
