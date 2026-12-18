// Traduzione inglese di it/remedy-estimates.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/remedy-estimates";

export default {
  "remedy.page.riskAssessment": "Open “Assess and treat”",

  "remedy.estimates.title": "Missing estimates",
  "remedy.estimates.waitWho": "Estimate for {application} awaited from the {team} team ({who})",
  "remedy.estimates.waitTeam": "Estimate for {application} awaited from the {team} team",
  "remedy.estimates.noTeam": "Estimate for {application}: the impact has no team, set it on the impact",
  "remedy.estimates.where": "The team gives it from the impact, which it finds in its “To do”.",
  "remedy.estimates.nudge": "Send a reminder",
  "remedy.estimates.nudgeAria": "Remind {who} about the estimate for {application}",
  "remedy.estimates.sent": "Reminder sent to {who}.",
  "remedy.estimates.already": "Already reminded in the last 24 hours.",
  "remedy.estimates.none": "The estimates have arrived: reload the page.",
} satisfies Translation<typeof it>;
