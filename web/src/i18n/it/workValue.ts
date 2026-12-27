// L'andamento del lavoro rispetto al piano e al budget: pages/finance/WorkValue.tsx.
import type { Source } from "../types";

export default {
  "workValue.title": "Rispetto al piano",
  "workValue.offer":
    "Regia può confrontare ogni mese il lavoro fatto con il piano e con i soldi spesi, e dire quanto costerà alla fine.",
  "workValue.start": "Segui l'andamento",
  "workValue.edit": "Cambia",
  "workValue.done": "Il lavoro fatto è il {done}%.",
  "workValue.late": "Secondo il piano oggi doveva essere il {planned}%: è in ritardo.",
  "workValue.ahead": "Secondo il piano oggi bastava il {planned}%: è in anticipo.",
  "workValue.onTime": "È quanto prevede il piano a oggi.",
  "workValue.noDates": "Nel piano mancano le date, quindi non si sa se è in ritardo.",
  "workValue.noSpend": "Fino a questo mese non ci sono spese.",
  "workValue.costMore":
    "Fino a {month} si sono spesi {spent} per un lavoro che nel budget vale {worth}: {diff} in più.",
  "workValue.costLess":
    "Fino a {month} si sono spesi {spent} per un lavoro che nel budget vale {worth}: {diff} in meno.",
  "workValue.costSame": "Fino a {month} si sono spesi {spent}, quanto vale nel budget il lavoro fatto.",
  "workValue.endOver": "Di questo passo alla fine costerà {total}, {diff} oltre il budget.",
  "workValue.endUnder": "Di questo passo alla fine costerà {total}, {diff} meno del budget.",
  "workValue.endSame": "Di questo passo alla fine costerà quanto il budget, {total}.",
  "workValue.noBudget": "Manca un budget approvato: senza, il confronto non si può fare.",
  "workValue.how": "Come si misura il lavoro fatto",
  "workValue.method.percent_complete": "Lo scrive chi segue il progetto",
  "workValue.method.work_packages": "Dalle attività del piano: contano per la loro stima, metà quando iniziano",
  "workValue.method.milestones": "Dalle attività del piano: contano tutte uguali, solo quando finiscono",
  "workValue.percent": "Lavoro fatto, in %",
  "workValue.percentBad": "Scrivi un numero da 0 a 100.",
  "workValue.save": "Salva",
  "workValue.stop": "Non seguire più",
  "workValue.months": "Grafico e mesi",
  "workValue.month": "Mese",
  "workValue.indexes":
    "Indici dell'earned value: CPI {cpi} (lavoro fatto diviso speso), SPI {spi} (lavoro fatto diviso piano).",
} satisfies Source;
