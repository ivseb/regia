// Review that nobody decides: it closes with the outcome calculated from the answers, or the team reviews it.
import type { Source } from "../types";

export default {
  "work.reviews.answersClose.willClose":
    "When you send it, it closes by itself: nobody has to review it. With these answers the outcome is “{outcome}”.",
  "work.reviews.answersClose.directives": {
    one: "The directive proposed by the answers counts as accepted.",
    other: "The {count} directives proposed by the answers count as accepted.",
  },
  "work.reviews.answersClose.notYet":
    "When you send it, it closes by itself with the outcome calculated from the answers. Some answers needed to calculate it are still missing: if you send it like this, the {team} team reviews it.",
  "work.reviews.answersClose.willGo": "When you send it, the {team} team reviews it: {why}.",
  "work.reviews.answersClose.went": "It did not close by itself: {why}.",
  "work.reviews.answersClose.why.missing": "some answers needed to calculate the outcome were missing",
  "work.reviews.answersClose.why.no_score": "the questionnaire does not calculate an outcome",
  "work.reviews.answersClose.why.no_outcome": "with these answers the questionnaire proposes no outcome",
  "work.reviews.answersClose.why.directives": "the answers propose directives and a person has to choose the outcome",
  "work.reviews.answersClose.why.no_directives":
    "the calculated outcome needs directives and the answers do not lead to any",
  "work.reviews.answersClose.why.blocked": "closing it automatically did not work",
  "work.reviews.answersClose.send": "Send and close",
  "work.reviews.answersClose.closed": "Closed by the answers · {when}",
  "work.reviews.answersClose.disputeHelp":
    "The outcome was calculated from the answers. Write why it is not right: the {team} team looks at it and confirms or changes it. Until they decide, the review counts as open.",
  "work.reviews.answersClose.disputeSend": "Send to the team",
  "work.reviews.answersClose.previous": "Previous outcome: “{before}”, calculated from the answers",
  "work.elementsections.h.reviewClosedByAnswers":
    "{what} closed by itself with the outcome calculated from the answers: {outcome}",
  "work.elementsections.h.reviewAnswersToTeam": "{what} could not close by itself: the {team} team reviews it",
} satisfies Source;
