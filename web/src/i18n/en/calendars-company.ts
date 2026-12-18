// Traduzione inglese di it/calendars-company.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/calendars-company";

export default {
  "calendars.path": "configuration / calendars",
  "calendars.title": "Calendars",
  "calendars.nav": "Calendars",
  "calendars.intro":
    "The calendar says which days people work. Team capacity, the hours expected in timesheets and deadlines in working days all use it. If you change nothing, the Italian one applies: Monday to Friday and national holidays.",
  "calendars.readOnly":
    "You can see the calendars but not change them. Ask whoever administers the organization, whoever manages budgets, or the owner of the Organization area.",
  "calendars.list": "Calendars",
  "calendars.new": "New calendar",
  "calendars.newName": "New calendar",
  "calendars.default": "Default",
  "calendars.appliesAll": "Anyone without another calendar",
  "calendars.appliesN": { one: "{count} target", other: "{count} targets" },
  "calendars.appliesNone": "No targets",

  "calendars.name": "Name",
  "calendars.country": "Country of national holidays",
  "calendars.country.IT": "Italy",
  "calendars.country.none": "None: I add the holidays myself",
  "calendars.national": "Use the country's national holidays",
  "calendars.nationalHelp":
    "For Italy: New Year's Day, Epiphany, 25 April, 1 May, 2 June, Assumption, All Saints, Immaculate Conception, Christmas, Boxing Day and Easter Monday.",

  "calendars.week": "Working days of the week",
  "calendars.weekHelp":
    "For example Saturday too, or four days. A person's weekly hours are split across the days you pick.",

  "calendars.days": "Special days",
  "calendars.daysHelp":
    'Closures, patron saint day, extra holidays and days worked as an exception. With "Every year" they repeat on the same date each year.',
  "calendars.daysEmpty": "No special days.",
  "calendars.kind.patron": "Patron saint day",
  "calendars.kind.closure": "Company closure",
  "calendars.kind.holiday": "Holiday",
  "calendars.kind.working": "Day worked",
  "calendars.add.patron": "Add the patron saint day",
  "calendars.add.closure": "Add a closure",
  "calendars.add.holiday": "Add a holiday",
  "calendars.add.working": "Add a day worked",
  "calendars.day.kind": "Type",
  "calendars.day.name": "Name",
  "calendars.day.namePlaceholder": "For example: Saint Ambrose",
  "calendars.day.from": "From",
  "calendars.day.to": "To (optional)",
  "calendars.day.yearly": "Every year",
  "calendars.day.remove": "Remove",
  "calendars.day.nameFor": "Name of special day {n}",

  "calendars.applies": "Who it applies to",
  "calendars.appliesHelp":
    "A person uses, in this order: the calendar chosen for them, the one of their site (or of the sites above it), the default one. A team uses the calendar chosen for the team, then the one of its site.",
  "calendars.appliesDefault": "The default calendar applies to anyone without another calendar: it has no targets.",
  "calendars.units": "Sites and units",
  "calendars.unitsHelp": "They apply to the people of the unit and to its teams.",
  "calendars.teams": "Teams",
  "calendars.people": "People",

  "calendars.preview": "Month preview",
  "calendars.preview.prev": "Previous month",
  "calendars.preview.next": "Next month",
  "calendars.preview.count": { one: "{count} working day", other: "{count} working days" },
  "calendars.preview.workday": "Working",
  "calendars.preview.weekend": "Not working",
  "calendars.preview.national": "National holiday",
  "calendars.preview.working": "Worked",

  "calendars.change.name": "Name",
  "calendars.change.country": "Country",
  "calendars.change.national": "National holidays",
  "calendars.change.week": "Days of the week",
  "calendars.change.days": "Special day",
  "calendars.change.links": "Targets",
  "calendars.change.yearly": "every year",
  "calendars.change.nobody": "nobody",
  "calendars.impact":
    "Working-day counts change for the calendar's targets: team capacity, hours expected in timesheets and deadlines.",
  "calendars.impactDefault":
    "The default calendar applies to everyone without another calendar: team capacity, expected hours and deadlines change across the whole organization.",
  "calendars.publish": "Save the calendar",
  "calendars.create": "Create the calendar",

  "calendars.problem.name": "Give the calendar a name.",
  "calendars.problem.week": "Pick at least one working day of the week.",
  "calendars.problem.dayName": "Every special day needs a name.",
  "calendars.problem.dayDate": "Every special day needs a date.",
  "calendars.problem.dayOrder": "The end date cannot be before the start date.",

  "calendars.remove": "Delete the calendar",
  "calendars.removeConfirm": 'Delete the calendar "{name}"? Whoever used it moves to the default calendar.',
  "calendars.removeYes": "Yes, delete",
  "calendars.removeNo": "Cancel",
} satisfies Translation<typeof it>;
