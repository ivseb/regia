// Traduzione inglese di it/campaign.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/campaign";

export default {
  "campaign.crumb": "Demand",
  "campaign.title": "Campaigns",
  "campaign.intro":
    "The yearly demand cycle for a fiscal year: phases with dates, deadlines per program, portal invitations, the census until the budget of the year runs out and, at closing, the portfolio baseline.",
  "campaign.nuova": "New campaign",
  "campaign.tutte": "All campaigns",
  "campaign.vuoto.title": "No campaigns",
  "campaign.vuoto.text":
    "A campaign gathers the requests of a fiscal year and lines them up against the budget of the year. Create it from the year, invite the business people and open it.",
  "campaign.esercizio": "Fiscal year {year}",
  "campaign.richieste": { one: "{count} request", other: "{count} requests" },
  "campaign.currentStage": "Current phase",
  "campaign.noStage": "No phase in progress",
  "campaign.closedOn": "Closed on {when}",
  "campaign.open": "Open the campaign",
  "campaign.close": "Close the campaign…",
  "campaign.schede": "Campaign sections",
  "campaign.scheda.fasi": "Phases and deadlines",
  "campaign.scheda.candidature": "Candidates",
  "campaign.scheda.censimento": "Census",
  "campaign.scheda.baseline": "Baseline",
  "campaign.stato.draft": "Being prepared",
  "campaign.stato.open": "Open",
  "campaign.stato.closed": "Closed",

  "campaign.plafond.nessuno": "The fiscal year has no budget",
  "campaign.plafond.impegnato": "{used} requested",
  "campaign.plafond.di": "{used} requested out of a {envelope} budget",
  "campaign.plafond.beyond": "{over} over the budget",

  "campaign.form.esercizio": "Fiscal year",
  "campaign.form.chooseFiscalYear": "Pick the fiscal year",
  "campaign.form.withCeiling": "with budget",
  "campaign.form.titolo": "Title",
  "campaign.form.proposedTitle": "Campaign {year}",
  "campaign.form.gruppo": "Group by (for example the program)",
  "campaign.form.groupHelp": "A request field. Deadlines and invitations are given per this group.",
  "campaign.form.subgroup": "Then by (for example the stream)",
  "campaign.form.noGroup": "None: a single group",
  "campaign.years.noneTitle": "There is no fiscal year yet",
  "campaign.years.noneText":
    "A campaign collects the requests of a fiscal year: create the fiscal year first, then the campaign.",
  "campaign.years.create": "Create the fiscal year in Finance",
  "campaign.years.askFinance": "Whoever manages finance creates it: ask someone with that role.",
  "campaign.years.allUsedTitle": "Every fiscal year already has its campaign",
  "campaign.years.allUsedText": "A new campaign needs another fiscal year.",
  "campaign.form.crea": "Create the campaign",

  "campaign.fase.dal": "from {from} to {to}",
  "campaign.fase.daSolo": "from {from}",
  "campaign.fase.fino": "until {to}",
  "campaign.fase.noDates": "no dates",
  "campaign.fasi.titolo": "Phases",
  "campaign.fasi.passo": "Phase {n}",
  "campaign.fasi.modifica": "Edit the phases",
  "campaign.fasi.nome": "Name",
  "campaign.fasi.inizio": "Start",
  "campaign.fasi.fine": "End",
  "campaign.fasi.salva": "Save the phases",

  "campaign.rules.title": "Campaign rules",
  "campaign.rules.help":
    "They are optional and apply only while the campaign is open. Requests with a regulatory obligation are exempt.",
  "campaign.rules.submissions": "Requests are sent only during the collection",
  "campaign.rules.submissionsHelp":
    "Outside the collection dates a request can be written and stays a draft. Requests already sent carry on.",
  "campaign.rules.budgets": "Budgets are approved after the comparison",
  "campaign.rules.budgetsHelp":
    "The year's budgets can be prepared, but go for approval only when the campaign closes. Those already sent stay where they are.",
  "campaign.fascia.sendFrom": "Requests can be sent from {from}. What you write before then is saved as a draft.",
  "campaign.fascia.sendUntil": "Requests can be sent until {to}.",
  "campaign.fascia.sendEnded": "The collection ended on {to}: what you write now is saved as a draft.",

  "campaign.scad.titolo": "Deadlines per group",
  "campaign.scad.aiuto":
    "The deadline of a phase for a program or stream. Seven days and one day before, whoever was invited for that group and demand management get a reminder if requests are still incomplete.",
  "campaign.scad.tutti": "All groups",
  "campaign.scad.late": {
    one: "Overdue by {days} d: {count} request still incomplete",
    other: "Overdue by {days} d: {count} requests still incomplete",
  },
  "campaign.scad.met": "Past, nothing incomplete",
  "campaign.scad.upcoming": "Coming up",
  "campaign.scad.upcomingIncomplete": {
    one: "Coming up: {count} request incomplete",
    other: "Coming up: {count} requests incomplete",
  },
  "campaign.scad.remove": "Remove",
  "campaign.scad.drop": "Remove the deadline of {name}",
  "campaign.scad.nuova": "Set a deadline",
  "campaign.scad.fase": "Phase",
  "campaign.scad.gruppo": "Group",
  "campaign.scad.subgroup": "Subgroup",
  "campaign.scad.data": "Deadline",
  "campaign.scad.nota": "Note (optional)",
  "campaign.scad.fixed": "Set the deadline",

  "campaign.cand.titolo": "Candidates per group",
  "campaign.cand.none": "No requests in the campaign.",
  "campaign.cand.nessuna":
    "No requests in the campaign: bring them in from the section below, or open the campaign so that portal requests join on their own.",
  "campaign.cand.noGroup": "No group",
  "campaign.cand.insideBeyond": "{inside} within the budget, {over} over",
  "campaign.cand.noEstimate": { one: "{count} without an estimate", other: "{count} without an estimate" },

  "campaign.inv.titolo": "People invited to the portal",
  "campaign.inv.aiuto":
    'Whoever is invited gets a notice and sees the campaign strip in the portal with their group\'s deadline. "New request" prefills the group.',
  "campaign.inv.helpDraft": "Invitations can be prepared now: the notice goes out when the campaign opens.",
  "campaign.inv.tutti": "No particular group",
  "campaign.inv.il": "invited on {when}",
  "campaign.inv.drop": "Remove the invitation of {name}",
  "campaign.inv.nuovo": "Invite a person",
  "campaign.inv.persona": "Person",
  "campaign.inv.gruppo": "Group they represent",
  "campaign.inv.invite": "Invite",

  "campaign.port.titolo": "Requests to bring into the campaign",
  "campaign.port.aiuto":
    "Live requests of the fiscal year that are not part of the campaign, for example those in triage, and those of another campaign, which move here.",
  "campaign.drop.titolo": "Requests in the campaign",
  "campaign.drop.button": "Remove from campaign",
  "campaign.drop.open": "Remove {key} from the campaign",
  "campaign.drop.conferma":
    "Remove {key} from the campaign? The request stays in the portfolio but no longer counts in the census or in this campaign's deadlines. You can bring it back below.",
  "campaign.drop.si": "Yes, remove",
  "campaign.drop.annulla": "Cancel",
  "campaign.port.nessuna": "There are no requests outside the campaign.",
  "campaign.port.sposta": "now in {name}",
  "campaign.port.carriesChoices": {
    one: "Bring the {count} selected request",
    other: "Bring the {count} selected requests",
  },
  "campaign.port.carryAll": {
    one: "Bring the request without a campaign",
    other: "Bring all {count} requests without a campaign",
  },

  "campaign.ws.titolo": "Workshop",
  "campaign.ws.aiuto":
    "Puts the requests of a group on a meeting's agenda as information items: these are the refinement workshops. The Design Authority assessment is configured as an assessment type on the request.",
  "campaign.ws.seduta": "Meeting",
  "campaign.ws.choose": "Pick the meeting",
  "campaign.ws.gruppo": "Requests of the group",
  "campaign.ws.noMeeting":
    "No scheduled meeting that you manage: meetings are set up from the committees page, or whoever manages one adds the requests to its agenda.",
  "campaign.ws.porta": "Put on the agenda",
  "campaign.ws.goToMeetings": "Go to committees",
  "campaign.ws.esito": "{added} requests put on the agenda, {already} already there.",

  "campaign.census.riepilogo": "Census summary",
  "campaign.census.plafond": "Budget of the year",
  "campaign.census.inside": "Within the budget",
  "campaign.census.beyond": "Over the budget",
  "campaign.census.resta": "Remaining",
  "campaign.census.noEstimate": "No estimate",
  "campaign.census.noEstimateHelp": "count as zero",
  "campaign.census.exceeded_many": {
    one: "{count} overdue deadline with incomplete requests",
    other: "{count} overdue deadlines with incomplete requests",
  },
  "campaign.census.elenco": "Requests in ranking order",
  "campaign.census.ordine": "Mandatory first, then by score",
  "campaign.census.none": "No requests in the ranking.",
  "campaign.census.vuoto":
    "No requests in the ranking: bring requests into the campaign from the Candidates section and move them out of Draft.",
  "campaign.census.richiesta": "Request",
  "campaign.census.gruppo": "Group",
  "campaign.census.importo": "Amount",
  "campaign.census.cumulative": "Cumulative",
  "campaign.census.esito": "Outcome",
  "campaign.census.posizione": "Position {n}",
  "campaign.census.obbligatoria": "Mandatory",
  "campaign.census.budgetSource": "approved budget",
  "campaign.census.estimateSource": "high estimate",
  "campaign.census.sourceNone": "no estimate",
  "campaign.census.cumulativeOf": "cumulative {value}",
  "campaign.census.insideTag": "Inside",
  "campaign.census.beyondTag": "Over",
  "campaign.census.linea": "The budget runs out here: {plafond}. Below it, requests stay out.",
  "campaign.census.outside": {
    one: "{count} request not yet in the ranking",
    other: "{count} requests not yet in the ranking",
  },
  "campaign.census.outsideHelp":
    "They are still in Draft or in a phase the ranking ignores: they do not count against the budget.",

  "campaign.base.titolo": "Portfolio baseline",
  "campaign.base.aiuto":
    "The snapshot of the census: requests, position, amount and whether they were inside the line. It never changes: a new snapshot is a new baseline and the old one stays.",
  "campaign.base.nessuna": "No baselines.",
  "campaign.base.noneWait": "No baseline yet: the first is written at closing.",
  "campaign.base.noneOpen": "No baseline yet: the first is written at closing, or from here.",
  "campaign.base.da": "by {name}",
  "campaign.base.sintesi": "{items} requests, {inside} within the budget, {total} in all",
  "campaign.base.dettaglio": "See the rows",
  "campaign.base.hide": "Hide",
  "campaign.base.righe": "Baseline rows",
  "campaign.base.nuova": "New baseline",
  "campaign.base.nota": "Note (optional)",
  "campaign.base.scrivi": "Take a new baseline",

  "campaign.close.titolo": "Close the campaign",
  "campaign.close.testo":
    "Closing writes the baseline, the snapshot of today's census, and cannot be undone. Requests do not move on their own.",
  "campaign.close.nota": "Baseline note (optional)",
  "campaign.close.sposta": "Requests over the budget move to",
  "campaign.close.remain": "They stay where they are",
  "campaign.close.moveHelp":
    'Only requests for which the process has a valid transition move, with the reason "Over the budget of the {year} campaign".',
  "campaign.close.conferma": "Close and take the baseline",

  "campaign.fascia.etichetta": "Demand campaign",
  "campaign.fascia.titolo": "{title}",
  "campaign.fascia.stageUntil": "{phase} until {until}",
  "campaign.fascia.scadenza": 'Deadline "{phase}": {due}',
  "campaign.fascia.deadlineGroup": 'Deadline "{phase}" for {group}: {due}',
  "campaign.fascia.gruppo": "Your new request will be assigned to {group}.",

  "campaign.notif.open": "“{campaign}” is open: bring your group's requests to the portal",
  "campaign.notif.invite": "You are invited to “{campaign}”: bring your group's requests to the portal",
  "campaign.notif.reminder":
    '“{campaign}”: the "{phase}" deadline is {due}, {incomplete} requests are still to be completed',
} satisfies Translation<typeof it>;
