// Configuration → Calendars (pages/Calendari.tsx): working days, company closures, patron saint
// days and calendars per site, team or person.
import type { Translation } from "../types";
import type it from "../it/calendari-azienda";

export default {
  "calendari.path": "configuration / calendars",
  "calendari.title": "Calendars",
  "calendari.nav": "Calendars",
  "calendari.intro":
    "The calendar says which days people work. Team capacity, the hours expected in timesheets and deadlines in working days all use it. If you change nothing, the Italian one applies: Monday to Friday and national holidays.",
  "calendari.readOnly":
    "You can see the calendars but not change them. Ask whoever administers the organization, whoever manages budgets, or the owner of the Organization area.",
  "calendari.list": "Calendars",
  "calendari.new": "New calendar",
  "calendari.newName": "New calendar",
  "calendari.default": "Default",
  "calendari.appliesAll": "Anyone without another calendar",
  "calendari.appliesN": { one: "{count} target", other: "{count} targets" },
  "calendari.appliesNone": "No targets",

  "calendari.name": "Name",
  "calendari.country": "Country of national holidays",
  "calendari.country.IT": "Italy",
  "calendari.country.none": "None: I add the holidays myself",
  "calendari.national": "Use the country's national holidays",
  "calendari.nationalHelp":
    "For Italy: New Year's Day, Epiphany, 25 April, 1 May, 2 June, Assumption, All Saints, Immaculate Conception, Christmas, Boxing Day and Easter Monday.",

  "calendari.week": "Working days of the week",
  "calendari.weekHelp":
    "For example Saturday too, or four days. A person's weekly hours are split across the days you pick.",

  "calendari.days": "Special days",
  "calendari.daysHelp":
    'Closures, patron saint day, extra holidays and days worked as an exception. With "Every year" they repeat on the same date each year.',
  "calendari.daysEmpty": "No special days.",
  "calendari.kind.patron": "Patron saint day",
  "calendari.kind.closure": "Company closure",
  "calendari.kind.holiday": "Holiday",
  "calendari.kind.working": "Day worked",
  "calendari.add.patron": "Add the patron saint day",
  "calendari.add.closure": "Add a closure",
  "calendari.add.holiday": "Add a holiday",
  "calendari.add.working": "Add a day worked",
  "calendari.day.kind": "Type",
  "calendari.day.name": "Name",
  "calendari.day.namePlaceholder": "For example: Saint Ambrose",
  "calendari.day.from": "From",
  "calendari.day.to": "To (optional)",
  "calendari.day.yearly": "Every year",
  "calendari.day.remove": "Remove",
  "calendari.day.nameFor": "Name of special day {n}",

  "calendari.applies": "Who it applies to",
  "calendari.appliesHelp":
    "A person uses, in this order: the calendar chosen for them, the one of their site (or of the sites above it), the default one. A team uses the calendar chosen for the team, then the one of its site.",
  "calendari.appliesDefault": "The default calendar applies to anyone without another calendar: it has no targets.",
  "calendari.units": "Sites and units",
  "calendari.unitsHelp": "They apply to the people of the unit and to its teams.",
  "calendari.teams": "Teams",
  "calendari.people": "People",

  "calendari.preview": "Month preview",
  "calendari.preview.prev": "Previous month",
  "calendari.preview.next": "Next month",
  "calendari.preview.count": { one: "{count} working day", other: "{count} working days" },
  "calendari.preview.workday": "Working",
  "calendari.preview.weekend": "Not working",
  "calendari.preview.national": "National holiday",
  "calendari.preview.working": "Worked",

  "calendari.change.name": "Name",
  "calendari.change.country": "Country",
  "calendari.change.national": "National holidays",
  "calendari.change.week": "Days of the week",
  "calendari.change.days": "Special day",
  "calendari.change.links": "Targets",
  "calendari.change.yearly": "every year",
  "calendari.change.nobody": "nobody",
  "calendari.impact":
    "Working-day counts change for the calendar's targets: team capacity, hours expected in timesheets and deadlines.",
  "calendari.impactDefault":
    "The default calendar applies to everyone without another calendar: team capacity, expected hours and deadlines change across the whole organization.",
  "calendari.publish": "Save the calendar",
  "calendari.create": "Create the calendar",

  "calendari.problem.name": "Give the calendar a name.",
  "calendari.problem.week": "Pick at least one working day of the week.",
  "calendari.problem.dayName": "Every special day needs a name.",
  "calendari.problem.dayDate": "Every special day needs a date.",
  "calendari.problem.dayOrder": "The end date cannot be before the start date.",

  "calendari.remove": "Delete the calendar",
  "calendari.removeConfirm": 'Delete the calendar "{name}"? Whoever used it moves to the default calendar.',
  "calendari.removeYes": "Yes, delete",
  "calendari.removeNo": "Cancel",
} satisfies Translation<typeof it>;
