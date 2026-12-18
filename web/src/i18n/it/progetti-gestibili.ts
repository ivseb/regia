// Schede dei progetti: ciò che si vedeva e ora si gestisce. Rischi del progetto, responsabile e eliminazione di una
// voce del piano, epic esistenti, richieste tolte dal progetto, deliverable del fornitore.
import type { Source } from "../types";

export default {
  "progetti.gestibili.risk.link": "Collega un rischio che c'è",
  "progetti.gestibili.risk.new": "Nuovo rischio",
  "progetti.gestibili.risk.search": "Cerca un rischio per nome o chiave",
  "progetti.gestibili.risk.attach": "Collega",
  "progetti.gestibili.risk.remove": "Togli",
  "progetti.gestibili.risk.removeAsk":
    "Togliere il collegamento fra {key} e il progetto? Il rischio resta nel registro.",
  "progetti.gestibili.risk.removeAskRequest":
    "Togliere il collegamento fra {key} e la richiesta {via}? Il rischio resta nel registro.",
  "progetti.gestibili.risk.removeYes": "Sì, togli",
  "progetti.gestibili.risk.per": "Si collega a {key}.",
  "progetti.gestibili.assignee": "Responsabile",
  "progetti.gestibili.epic.link": "Collega un'epic che c'è",
  "progetti.gestibili.epic.search": "Cerca un'epic per nome o chiave",
  "progetti.gestibili.epic.attach": "Collega",
  "progetti.gestibili.epic.detach": "Stacca",
  "progetti.gestibili.epic.detachAsk": "Staccare {epic} da questo work package? L'epic resta sulla board del team.",
  "progetti.gestibili.epic.detachYes": "Sì, stacca",
  "progetti.gestibili.remove.title": "Elimina la voce",
  "progetti.gestibili.remove.label": "Elimina dal piano",
  "progetti.gestibili.remove.ask": "Eliminare «{title}» dal piano?",
  "progetti.gestibili.remove.activities": "Si eliminano anche le sue {count} attività.",
  "progetti.gestibili.remove.deps": "Le dipendenze da e verso questa voce si tolgono.",
  "progetti.gestibili.remove.epics":
    "Le {count} epic dei team non si cancellano: restano sulle loro board, senza più il work package.",
  "progetti.gestibili.remove.supplier":
    "Se ci sono già SAL o deliverable consegnati non si elimina: si annulla dalla testata.",
  "progetti.gestibili.remove.baseline": "Era nella baseline: toglierla conta come scostamento di perimetro.",
  "progetti.gestibili.remove.final": "Da qui non si annulla.",
  "progetti.gestibili.remove.yes": "Sì, elimina",
  "progetti.gestibili.request.detach": "Togli dal progetto",
  "progetti.gestibili.request.detachAsk":
    "Togliere {key} dal progetto? I work package nati dai suoi impatti restano nel progetto. Poi potrai collegare la richiesta a un altro progetto.",
  "progetti.gestibili.request.detachYes": "Sì, togli",
  "progetti.gestibili.deliverable.edit": "Modifica",
  "progetti.gestibili.deliverable.save": "Salva",
  "progetti.gestibili.deliverable.cancel": "Annulla il deliverable",
  "progetti.gestibili.deliverable.cancelAsk": "Annullare «{title}»? Non si consegna più.",
  "progetti.gestibili.deliverable.cancelYes": "Sì, annulla",
  "progetti.gestibili.deliverable.cancelNo": "Il processo di questo deliverable non ha il passaggio «Annulla».",
} satisfies Source;
