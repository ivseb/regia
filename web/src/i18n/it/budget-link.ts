// Budget di progetto collegato a un nodo dell'albero dei budget: il campo «Attinge da» nel budget di un elemento
// e l'elenco dei budget nel pannello del nodo. Chiavi «budget.link.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "budget.link.label": "Attinge da",
  "budget.link.none": "Nessuno: questo budget non usa soldi già stanziati a un'area o a un progetto",
  "budget.link.pick": "Scegli un nodo",
  "budget.link.optionDetail": "{amount} disponibili",
  "budget.link.thisElement": "Nodo del progetto",
  "budget.link.noOptions":
    "Questo elemento non ha nodi nell'albero dei budget che tu veda, in un periodo aperto dell'esercizio.",
  "budget.link.needsElement": "Scrivi la chiave dell'elemento per vedere i nodi da cui può attingere.",
  "budget.link.help":
    "Facoltativo. L'invio e l'approvazione controllano che il budget stia nello stanziamento del nodo; l'approvazione lo impegna.",
  "budget.link.allocated": "Stanziato",
  "budget.link.others": "Già impegnato da altri",
  "budget.link.available": "Disponibile",
  "budget.link.uses": "Questo budget ne usa",
  "budget.link.after": "Dopo resterebbero",
  "budget.link.exceeds": "Il budget supera il disponibile di {amount}: l'invio verrebbe rifiutato.",
  "budget.link.forecastNote": "Una previsione a finire non impegna il nodo.",
  "budget.link.unlink": "Scollega",
  "budget.link.unlinkConfirm": "Sì, scollega",
  "budget.link.unlinkHelp":
    "Scollegare il budget dal nodo? Non impegnerà più lo stanziamento. Se l'unità ha uno stanziamento nell'esercizio, il budget scollegato non si potrà inviare finché non si sceglie un nodo.",
  "budget.link.hidden": "Nodo non visibile",
  "budget.link.hiddenHelp": "Il budget attinge da un nodo che non vedi: ne resta l'effetto, non i numeri.",
  "budget.link.readOnly": "Solo la finanza collega un budget a un nodo.",
  "budget.link.noLink": "Non usa soldi già stanziati a un'area o a un progetto",
  "budget.link.period": "Periodo {period}",
  "budget.link.linking": "Collego…",
  // Pannello del nodo
  "budget.tab.budgets": "Budget di progetto",
  "budget.link.nodeEmpty": "Nessun budget di progetto attinge da questo nodo.",
  "budget.link.nodeHelp": "Si collega dal budget dell'elemento (campo «Attinge da»).",
  "budget.link.col.element": "Elemento",
  "budget.link.col.version": "Versione",
  "budget.link.col.status": "Stato",
  "budget.link.col.total": "Totale",
  "budget.link.col.committed": "Impegnato",
  "budget.link.nodeTotal": "Impegnato dai budget: {amount} su {allocated}",
  "budget.reqlink.title": "Budget e nodo da cui attinge",
  "budget.reqlink.budget": "Budget {year} · {version}",
  "budget.reqlink.open": "Apri in Finanza",
  "budget.reqlink.empty":
    "Questa richiesta non ha ancora un budget: con «Prepara il budget» lo crei, e il nodo da cui attinge viene proposto dall'unità richiedente (si può cambiare).",
} satisfies Source;
