// Impostazioni della Finanza: CostCategories.tsx, FundingSources.tsx, ExchangeRates.tsx, AlertSettings.tsx.
import type { Source } from "../types";

export default {
  "financeSettings.code": "Code in imported sheets",
  "financeSettings.categories": "What money is spent on",
  "financeSettings.categoriesHelp":
    "These are the items to choose from when writing a budget or recording an invoice. A deactivated item stays where it is already used.",
  "financeSettings.nature": "Type of spending",
  "financeSettings.sourcing": "Who provides it",
  "financeSettings.sourcing.internal": "In-house people",
  "financeSettings.sourcing.external": "Suppliers",
  "financeSettings.addCategory": "Add a spending item",
  "financeSettings.sources": "Who funds it",
  "financeSettings.sourcesHelp":
    "Needed only when funds come from several places, such as a grant or the parent company: each budget item can say which one.",
  "financeSettings.addSource": "Add a source",
  "financeSettings.currencies": "Other currencies",
  "financeSettings.currenciesNone":
    "Everything is counted in {currency}. To record spending in another currency, add its exchange rate first.",
  "financeSettings.currenciesUsed":
    "Everything is counted in {currency}. Each expense uses the rate valid on its date and keeps it: costs already recorded do not change.",
  "financeSettings.from": "Valid from",
  "financeSettings.worth": "What 1 is worth",
  "financeSettings.rate": "1 {currency} in {base}",
  "financeSettings.rateBad": "Enter a number greater than zero, for example 0.92.",
  "financeSettings.addRate": "Add an exchange rate",
  "financeSettings.alerts": "Alerts and Portfolio",
  "financeSettings.thresholds": "Alert when this much is spent (in %)",
  "financeSettings.thresholdsHelp":
    "One or more percentages of the budget, separated by a comma. Both spent and ordered amounts count; the notice goes to the project lead, the sponsor and the business owner.",
  "financeSettings.thresholdsBad": "Enter whole percentages from 1 to 200, separated by a comma.",
  "financeSettings.basis": "The Portfolio compares requests with",
  "financeSettings.basis.residual": "The money still free",
  "financeSettings.basis.envelope": "The whole budget of the year",
  "financeSettings.hours": "Recorded hours count as",
} satisfies Source;
