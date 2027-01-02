// Organization chart and who gives opinions (pages/organization).
import type { Source } from "../types";

export default {
  "organization.chart.title": "Organization chart",
  "organization.chart.intro":
    "How the organization is structured. Select a box to see its people, change it, move it or add something below it.",
  "organization.chart.empty":
    "There are no departments yet. Add the first one, usually the company, or import the list from a file. If you work on your own you can do without.",
  "organization.chart.add": "Add department",
  "organization.chart.create": "Add",
  "organization.chart.import": "Import",
  "organization.chart.reorgs": "Prepare a reorganization",
  "organization.chart.hideArchived": "Hide archived",
  "organization.chart.search": "Search for a department or a person",
  "organization.chart.morePeople": "The first {count} people are shown. Type the full name to find the others.",
  "organization.chart.notFound": "No department and no person with this name.",
  "organization.chart.todo": "To complete:",
  "organization.chart.missingLeads": {
    one: "{count} department without a manager",
    other: "{count} departments without a manager",
  },
  "organization.chart.missingAdvice": { one: "{count} opinion to assign", other: "{count} opinions to assign" },
  "organization.chart.noLead": "Manager to be assigned",
  "organization.chart.assignLater": "To be assigned",
  "organization.chart.gives": "Gives the opinion: {names}",
  "organization.chart.givesTitle": "Opinions it gives",
  "organization.chart.showBelow": { one: "Show {count} below", other: "Show {count} below" },
  "organization.chart.hideBelow": "Hide those below",
  "organization.chart.loose": "Without a company above",
  "organization.chart.suppliers": { one: "{count} supplier", other: "{count} suppliers" },
  "organization.chart.under": "Under",
  "organization.chart.moveUnder": "Move {name} under",
  "organization.chart.moveWith": {
    one: "{count} department below moves too.",
    other: "The {count} departments below move too.",
  },
  "organization.mine.units": { one: "My department", other: "My departments" },
  "organization.mine.programs": { one: "My programme", other: "My programmes" },
  "organization.mine.below": "Under {name}",
  "organization.mine.wholeChart": "See the whole organization chart",
  "organization.mine.none": "You don't lead any department. The organization chart shows who leads what.",
  "organization.advice.title": "Who gives opinions",
  "organization.advice.intro":
    "Some requests need an opinion. For each one choose the department that gives it. While it is unassigned the request waits and Regia notifies the administrators.",
  "organization.advice.who": "Who gives the opinion: {name}",
  "organization.advice.unassigned": "To be assigned",
  "organization.advice.notNeeded": "We don't need it",
  "organization.advice.types": "Covers: {names}",
  "organization.advice.waiting": {
    one: "{count} opinion already requested is waiting for someone",
    other: "{count} opinions already requested are waiting for someone",
  },
} satisfies Source;
