// Traduzione inglese di it/settings-involve-team.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-involve-team";

export default {
  "settings.coinvolgi.path": "configuration / involve a team",
  "settings.coinvolgi.title": "Involve a team",
  "settings.coinvolgi.button": "Involve a team",
  "settings.coinvolgi.intro":
    "In a few steps you say which team to involve, when, and what it must do. The system writes the rest: review type, process rule and new version.",
  "settings.coinvolgi.whoCan":
    "Involving a team changes a process: whoever administers processes or the organization does it. Ask them, and say which team is needed and when.",
  "settings.coinvolgi.passi": "Wizard steps",
  "settings.coinvolgi.passo": "{n}. {name}",
  "settings.coinvolgi.passo.team": "Which team",
  "settings.coinvolgi.passo.quando": "When",
  "settings.coinvolgi.passo.cosa": "What it does",
  "settings.coinvolgi.passo.conferma": "Confirm",
  "settings.coinvolgi.avanti": "Next",
  "settings.coinvolgi.indietro": "Back",

  "settings.coinvolgi.team.titolo": "Which team do you want to involve?",
  "settings.coinvolgi.team.existing": "A team that already exists",
  "settings.coinvolgi.team.choose": "Choose the team",
  "settings.coinvolgi.team.nuovo": "A new team: create it now",
  "settings.coinvolgi.team.nome": "Team name",
  "settings.coinvolgi.team.onlyExisting":
    "You can choose a team that already exists. Creating a new one requires permission to edit the architecture: ask your organization administrator.",

  "settings.coinvolgi.quando.titolo": "When does it come into play?",
  "settings.coinvolgi.quando.processo": "For which process",
  "settings.coinvolgi.quando.chooseProcess": "Choose the process",
  "settings.coinvolgi.quando.fase": "At which moment",
  "settings.coinvolgi.quando.onCreation": "As soon as the request is created",
  "settings.coinvolgi.quando.entrando": 'When the request enters "{phase}"',
  "settings.coinvolgi.quando.condizione": "Only if",
  "settings.coinvolgi.quando.conditionHelp": "Optional: without a condition the team is involved for every request.",
  "settings.coinvolgi.quando.richieste": "requests",
  "settings.coinvolgi.quando.noProcess": 'There is no process for requests yet: create one from "Processes".',

  "settings.coinvolgi.cosa.titolo": "What must the team do?",
  "settings.coinvolgi.cosa.parere": "Give an opinion",
  "settings.coinvolgi.cosa.opinionHelp":
    "The team fills in a questionnaire and decides the outcome. The starting questionnaire is minimal: you edit it afterwards.",
  "settings.coinvolgi.cosa.obbligatorio": "The opinion is mandatory",
  "settings.coinvolgi.cosa.lavoro": "Do some work",
  "settings.coinvolgi.cosa.workHelp":
    "The request opens an impact for the team. When the team accepts it an epic is created in its space, and progress flows back to the request.",

  "settings.coinvolgi.conferma.titolo": "Here is what will be written",
  "settings.coinvolgi.conferma.scrivi": "Confirm and write",
  "settings.coinvolgi.sintesi.intro": "If you confirm, the system writes these things:",
  "settings.coinvolgi.sintesi.introFact": "The system has written these things:",
  "settings.coinvolgi.sintesi.newTeam": 'new team "{team}", with its own work space',
  "settings.coinvolgi.sintesi.typeRequired": 'new review type "{name}", mandatory',
  "settings.coinvolgi.sintesi.typeOptional": 'new review type "{name}", optional',
  "settings.coinvolgi.sintesi.questionario":
    "a starting questionnaire with two questions, which you can change afterwards",
  "settings.coinvolgi.sintesi.regola": 'new rule in the "{process}" process: {event} {does}',
  "settings.coinvolgi.sintesi.ruleCondition": 'new rule in the "{process}" process: {event}, if {condition}, {does}',
  "settings.coinvolgi.sintesi.entrando": 'on entering "{phase}"',
  "settings.coinvolgi.sintesi.onCreation": "as soon as the request is created",
  "settings.coinvolgi.sintesi.opensOpinion": "it opens the opinion",
  "settings.coinvolgi.sintesi.createImpact": 'it creates the impact for the "{team}" team',
  "settings.coinvolgi.sintesi.e": " and ",
  "settings.coinvolgi.sintesi.versione": 'new version {n} of the "{process}" process',
  "settings.coinvolgi.sintesi.emptyTeam":
    'The "{team}" team has no people: add them in Organization, otherwise nobody will be able to give the opinion.',
  "settings.coinvolgi.sintesi.started_f_pl":
    "Requests already started stay on their version of the process: the rule applies to new ones.",

  "settings.coinvolgi.fatto.titolo": 'The "{team}" team is involved',
  "settings.coinvolgi.fatto.seeRule": "See the rule",
  "settings.coinvolgi.fatto.editQuestionnaire": "Edit the questionnaire",
  "settings.coinvolgi.fatto.altro": "Involve another team",
} satisfies Translation<typeof it>;
