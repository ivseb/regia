// Disagreement on a review outcome: it goes up one level, which decides.
import type { Source } from "../types";

export default {
  "lavoro.disaccordo.inAttesa": "Disputed outcome · pending decision",
  "lavoro.disaccordo.vedi": "View dispute",
  "lavoro.disaccordo.aperte": "Only open reviews, including disputes ({n})",
  "lavoro.disaccordo.mie": "Only required questions you can complete ({n})",
  "lavoro.disaccordo.tutte": "Show all questions",
  "lavoro.disaccordo.restano": "You have {n} required answers left.",
  "lavoro.disaccordo.titolo": "Disagreement on the outcome",
  "lavoro.disaccordo.apri": "I disagree with the outcome",
  "lavoro.disaccordo.apriAiuto":
    "The review goes up to the level above whoever decided, which confirms the outcome or changes it. Until then the review counts as open.",
  "lavoro.disaccordo.perche": "Why you disagree",
  "lavoro.disaccordo.invia": "Send to the level above",
  "lavoro.disaccordo.annulla": "Cancel",
  "lavoro.disaccordo.aperto": "Waiting for the decision: {who} decides.",
  "lavoro.disaccordo.confermato": "Outcome confirmed: it stays “{after}”.",
  "lavoro.disaccordo.cambiato": "Outcome changed: from “{before}” to “{after}”.",
  "lavoro.disaccordo.di": "Opened by {who} · {when}",
  "lavoro.disaccordo.decisoDa": "Decided by {who} · {when}",
  "lavoro.disaccordo.prima": "Previous outcome: “{before}”, by {who}",
  "lavoro.disaccordo.ufficio":
    "You decide as administrator in place of whoever should — {who}. The reason stays in the history.",
  "lavoro.disaccordo.decidiAiuto":
    "Confirm the outcome or pick another one. If needed, review the prescriptions above first.",
  "lavoro.disaccordo.esito": "Outcome after the disagreement",
  "lavoro.disaccordo.attuale": "current outcome",
  "lavoro.disaccordo.motivo": "Why you decide this way",
  "lavoro.disaccordo.conferma": "Confirm the outcome",
  "lavoro.disaccordo.cambia": "Change the outcome",
  "lavoro.disaccordo.coda": "Disagreements to decide",
  "lavoro.disaccordo.codaAiuto":
    "Whoever asked for the review disagrees with your team's outcome: you confirm or change it.",
  "lavoro.notifications.review.dispute":
    "{actor} disagrees with the outcome of {key} (<b>{outcome}</b>): the decision is yours",
  "lavoro.notifications.review.dispute_confirmed": "Disagreement on {key}: the outcome stays <b>{outcome}</b>",
  "lavoro.notifications.review.dispute_changed": "Disagreement on {key}: the outcome changes to <b>{outcome}</b>",
  "lavoro.elementsections.h.reviewDisputeOpened":
    "disagrees with the outcome of review {what} ({outcome}): {who} decides",
  "lavoro.elementsections.h.reviewDisputeConfirmed":
    "decided on the disagreement: the outcome of review {what} stays {outcome}",
  "lavoro.elementsections.h.reviewDisputeChanged":
    "decided on the disagreement: the outcome of review {what} changes from {previous} to {outcome}",
} satisfies Source;
