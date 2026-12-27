// L'andamento del lavoro rispetto al piano e al budget: pages/finance/WorkValue.tsx.
import type { Source } from "../types";

export default {
  "workValue.title": "Against the plan",
  "workValue.offer":
    "Regia can compare the work done with the plan and the money spent every month, and tell what it will cost in the end.",
  "workValue.start": "Follow progress",
  "workValue.edit": "Change",
  "workValue.done": "{done}% of the work is done.",
  "workValue.late": "The plan expected {planned}% by today: it is late.",
  "workValue.ahead": "The plan expected {planned}% by today: it is ahead.",
  "workValue.onTime": "That is what the plan expects by today.",
  "workValue.noDates": "The plan has no dates, so there is no way to tell whether it is late.",
  "workValue.noSpend": "No spending up to this month.",
  "workValue.costMore": "Up to {month}, {spent} spent on work worth {worth} in the budget: {diff} more.",
  "workValue.costLess": "Up to {month}, {spent} spent on work worth {worth} in the budget: {diff} less.",
  "workValue.costSame": "Up to {month}, {spent} spent, as much as the work done is worth in the budget.",
  "workValue.endOver": "At this pace it will cost {total} in the end, {diff} over the budget.",
  "workValue.endUnder": "At this pace it will cost {total} in the end, {diff} below the budget.",
  "workValue.endSame": "At this pace it will cost as much as the budget in the end, {total}.",
  "workValue.noBudget": "There is no approved budget: without one there is nothing to compare.",
  "workValue.how": "How the work done is measured",
  "workValue.method.percent_complete": "Whoever runs the project writes it",
  "workValue.method.work_packages": "From the plan activities: weighted by estimate, half when they start",
  "workValue.method.milestones": "From the plan activities: all equal, only when they finish",
  "workValue.percent": "Work done, in %",
  "workValue.percentBad": "Enter a number from 0 to 100.",
  "workValue.save": "Save",
  "workValue.stop": "Stop following",
  "workValue.months": "Chart and months",
  "workValue.month": "Month",
  "workValue.indexes":
    "Earned value indexes: CPI {cpi} (work done divided by spending), SPI {spi} (work done divided by plan).",
} satisfies Source;
