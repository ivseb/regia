// Schede dei progetti: ciò che si vedeva e ora si gestisce. Rischi del progetto, responsabile e eliminazione di una
// voce del piano, epic esistenti, richieste tolte dal progetto, deliverable del fornitore.
import type { Source } from "../types";

export default {
  "projects.manageables.risk.link": "Collega un rischio che c'è",
  "projects.manageables.risk.new": "Nuovo rischio",
  "projects.manageables.risk.search": "Cerca un rischio per nome o chiave",
  "projects.manageables.risk.attach": "Collega",
  "projects.manageables.risk.remove": "Togli",
  "projects.manageables.risk.removeAsk":
    "Togliere il collegamento fra {key} e il progetto? Il rischio resta nel registro.",
  "projects.manageables.risk.removeAskRequest":
    "Togliere il collegamento fra {key} e la richiesta {via}? Il rischio resta nel registro.",
  "projects.manageables.risk.removeYes": "Sì, togli",
  "projects.manageables.risk.per": "Si collega a {key}.",
  "projects.manageables.assignee": "Responsabile",
  "projects.manageables.epic.link": "Collega un'epic che c'è",
  "projects.manageables.epic.search": "Cerca un'epic per nome o chiave",
  "projects.manageables.epic.attach": "Collega",
  "projects.manageables.epic.detach": "Stacca",
  "projects.manageables.epic.detachAsk": "Staccare {epic} da questo work package? L'epic resta sulla board del team.",
  "projects.manageables.epic.detachYes": "Sì, stacca",
  "projects.manageables.remove.title": "Elimina la voce",
  "projects.manageables.remove.label": "Elimina dal piano",
  "projects.manageables.remove.ask": "Eliminare «{title}» dal piano?",
  "projects.manageables.remove.activities": "Si eliminano anche le sue {count} attività.",
  "projects.manageables.remove.deps": "Le dipendenze da e verso questa voce si tolgono.",
  "projects.manageables.remove.epics":
    "Le {count} epic dei team non si cancellano: restano sulle loro board, senza più il work package.",
  "projects.manageables.remove.supplier":
    "Se ci sono già SAL o deliverable consegnati non si elimina: si annulla dalla testata.",
  "projects.manageables.remove.baseline": "Era nella baseline: toglierla conta come scostamento di perimetro.",
  "projects.manageables.remove.final": "Da qui non si annulla.",
  "projects.manageables.remove.yes": "Sì, elimina",
  "projects.manageables.request.detach": "Togli dal progetto",
  "projects.manageables.request.detachAsk":
    "Togliere {key} dal progetto? I work package nati dai suoi impatti restano nel progetto. Poi potrai collegare la richiesta a un altro progetto.",
  "projects.manageables.request.detachYes": "Sì, togli",
  "projects.manageables.deliverable.edit": "Modifica",
  "projects.manageables.deliverable.save": "Salva",
  "projects.manageables.deliverable.cancel": "Annulla il deliverable",
  "projects.manageables.deliverable.cancelAsk": "Annullare «{title}»? Non si consegna più.",
  "projects.manageables.deliverable.cancelYes": "Sì, annulla",
  "projects.manageables.deliverable.cancelNo": "Il processo di questo deliverable non ha il passaggio «Annulla».",
} satisfies Source;
