// Traduzione inglese di it/work-disagreement.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "work.disaccordo.inAttesa": "Disputed outcome · pending decision",
  "work.disaccordo.vedi": "View dispute",
  "work.disaccordo.aperte": "Only open reviews, including disputes ({n})",
  "work.disaccordo.mie": "Only required questions you can complete ({n})",
  "work.disaccordo.tutte": "Show all questions",
  "work.disaccordo.restano": "You have {n} required answers left.",
  "work.disaccordo.titolo": "Disagreement on the outcome",
  "work.disaccordo.apri": "I disagree with the outcome",
  "work.disaccordo.apriAiuto":
    "The review goes up to the level above whoever decided, which confirms the outcome or changes it. Until then the review counts as open.",
  "work.disaccordo.perche": "Why you disagree",
  "work.disaccordo.invia": "Send to the level above",
  "work.disaccordo.annulla": "Cancel",
  "work.disaccordo.aperto": "Waiting for the decision: {who} decides.",
  "work.disaccordo.confermato": "Outcome confirmed: it stays “{after}”.",
  "work.disaccordo.cambiato": "Outcome changed: from “{before}” to “{after}”.",
  "work.disaccordo.di": "Opened by {who} · {when}",
  "work.disaccordo.decisoDa": "Decided by {who} · {when}",
  "work.disaccordo.prima": "Previous outcome: “{before}”, by {who}",
  "work.disaccordo.ufficio":
    "You decide as administrator in place of whoever should — {who}. The reason stays in the history.",
  "work.disaccordo.decidiAiuto":
    "Confirm the outcome or pick another one. If needed, review the prescriptions above first.",
  "work.disaccordo.esito": "Outcome after the disagreement",
  "work.disaccordo.attuale": "current outcome",
  "work.disaccordo.motivo": "Why you decide this way",
  "work.disaccordo.conferma": "Confirm the outcome",
  "work.disaccordo.cambia": "Change the outcome",
  "work.disaccordo.coda": "Disagreements to decide",
  "work.disaccordo.codaAiuto":
    "Whoever asked for the review disagrees with your team's outcome: you confirm or change it.",
  "work.notifications.review.dispute":
    "{actor} disagrees with the outcome of {key} (<b>{outcome}</b>): the decision is yours",
  "work.notifications.review.dispute_confirmed": "Disagreement on {key}: the outcome stays <b>{outcome}</b>",
  "work.notifications.review.dispute_changed": "Disagreement on {key}: the outcome changes to <b>{outcome}</b>",
  "work.elementsections.h.reviewDisputeOpened":
    "disagrees with the outcome of review {what} ({outcome}): {who} decides",
  "work.elementsections.h.reviewDisputeConfirmed":
    "decided on the disagreement: the outcome of review {what} stays {outcome}",
  "work.elementsections.h.reviewDisputeChanged":
    "decided on the disagreement: the outcome of review {what} changes from {previous} to {outcome}",
} satisfies Source;
