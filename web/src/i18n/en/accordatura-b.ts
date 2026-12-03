import type { Translation } from "../types";
import type it from "../it/accordatura-b";

export default {
  "accordatura.b.crumb.ranking": "portfolio / ranking",
  "accordatura.b.crumb.cabina": "portfolio / cockpit",
  "accordatura.b.crumb.finance": "finance and budget / request budgets",
  "accordatura.b.crumb.budgetTree": "finance and budget / budget by area",
  "accordatura.b.finance.title": "Finance and budget",
  "accordatura.b.tab.requests": "Request budgets",
  "accordatura.b.tab.areas": "Budget by area",
  "accordatura.b.tab.ranking": "Ranking",
  "accordatura.b.tab.cabina": "Cockpit",
  "accordatura.b.tab.committees": "Committees",
  "accordatura.b.ver.plain": "v{version}",
  "accordatura.b.ver.revised": "v{version} (revision)",
  "accordatura.b.ver.forecast": "v{version} (forecast)",
  "accordatura.b.budget.emptyProject": "This project has no budget yet: create it in Finance from its request, and pick the node it draws from there.",
  "accordatura.b.ms.openPlan": "Open the Plan",
  "accordatura.b.mode.lockedEpic": "The delivery mode cannot be changed: the epic is already on the team board.",
  "accordatura.b.mode.lockedActivities": "The delivery mode cannot be changed: the work package already has activities.",
  "accordatura.b.minutes.notStarted": "The minutes are drawn up from attendance and decisions once the meeting starts.",
} satisfies Translation<typeof it>;
