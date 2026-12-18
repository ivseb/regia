// Schede dei progetti: ciò che si vedeva e ora si gestisce. Rischi del progetto, responsabile e eliminazione di una
// voce del piano, epic esistenti, richieste tolte dal progetto, deliverable del fornitore.
import type { Source } from "../types";

export default {
  "projects.gestibili.risk.link": "Collega un rischio che c'è",
  "projects.gestibili.risk.new": "Nuovo rischio",
  "projects.gestibili.risk.search": "Cerca un rischio per nome o chiave",
  "projects.gestibili.risk.attach": "Collega",
  "projects.gestibili.risk.remove": "Togli",
  "projects.gestibili.risk.removeAsk":
    "Togliere il collegamento fra {key} e il progetto? Il rischio resta nel registro.",
  "projects.gestibili.risk.removeAskRequest":
    "Togliere il collegamento fra {key} e la richiesta {via}? Il rischio resta nel registro.",
  "projects.gestibili.risk.removeYes": "Sì, togli",
  "projects.gestibili.risk.per": "Si collega a {key}.",
  "projects.gestibili.assignee": "Responsabile",
  "projects.gestibili.epic.link": "Collega un'epic che c'è",
  "projects.gestibili.epic.search": "Cerca un'epic per nome o chiave",
  "projects.gestibili.epic.attach": "Collega",
  "projects.gestibili.epic.detach": "Stacca",
  "projects.gestibili.epic.detachAsk": "Staccare {epic} da questo work package? L'epic resta sulla board del team.",
  "projects.gestibili.epic.detachYes": "Sì, stacca",
  "projects.gestibili.remove.title": "Elimina la voce",
  "projects.gestibili.remove.label": "Elimina dal piano",
  "projects.gestibili.remove.ask": "Eliminare «{title}» dal piano?",
  "projects.gestibili.remove.activities": "Si eliminano anche le sue {count} attività.",
  "projects.gestibili.remove.deps": "Le dipendenze da e verso questa voce si tolgono.",
  "projects.gestibili.remove.epics":
    "Le {count} epic dei team non si cancellano: restano sulle loro board, senza più il work package.",
  "projects.gestibili.remove.supplier":
    "Se ci sono già SAL o deliverable consegnati non si elimina: si annulla dalla testata.",
  "projects.gestibili.remove.baseline": "Era nella baseline: toglierla conta come scostamento di perimetro.",
  "projects.gestibili.remove.final": "Da qui non si annulla.",
  "projects.gestibili.remove.yes": "Sì, elimina",
  "projects.gestibili.request.detach": "Togli dal progetto",
  "projects.gestibili.request.detachAsk":
    "Togliere {key} dal progetto? I work package nati dai suoi impatti restano nel progetto. Poi potrai collegare la richiesta a un altro progetto.",
  "projects.gestibili.request.detachYes": "Sì, togli",
  "projects.gestibili.deliverable.edit": "Modifica",
  "projects.gestibili.deliverable.save": "Salva",
  "projects.gestibili.deliverable.cancel": "Annulla il deliverable",
  "projects.gestibili.deliverable.cancelAsk": "Annullare «{title}»? Non si consegna più.",
  "projects.gestibili.deliverable.cancelYes": "Sì, annulla",
  "projects.gestibili.deliverable.cancelNo": "Il processo di questo deliverable non ha il passaggio «Annulla».",
} satisfies Source;
