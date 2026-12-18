import type { Translation } from "../types";
import type it from "../it/configurazione-coinvolgi";

export default {
  "configurazione.coinvolgi.path": "configuration / involve a team",
  "configurazione.coinvolgi.title": "Involve a team",
  "configurazione.coinvolgi.button": "Involve a team",
  "configurazione.coinvolgi.intro":
    "In a few steps you say which team to involve, when, and what it must do. The system writes the rest: review type, process rule and new version.",
  "configurazione.coinvolgi.passi": "Wizard steps",
  "configurazione.coinvolgi.passo": "{n}. {name}",
  "configurazione.coinvolgi.passo.team": "Which team",
  "configurazione.coinvolgi.passo.quando": "When",
  "configurazione.coinvolgi.passo.cosa": "What it does",
  "configurazione.coinvolgi.passo.conferma": "Confirm",
  "configurazione.coinvolgi.avanti": "Next",
  "configurazione.coinvolgi.indietro": "Back",

  "configurazione.coinvolgi.team.titolo": "Which team do you want to involve?",
  "configurazione.coinvolgi.team.esistente": "A team that already exists",
  "configurazione.coinvolgi.team.scegli": "Choose the team",
  "configurazione.coinvolgi.team.nuovo": "A new team: create it now",
  "configurazione.coinvolgi.team.nome": "Team name",
  "configurazione.coinvolgi.team.soloEsistenti":
    "You can choose a team that already exists. Creating a new one requires permission to edit the architecture: ask your organization administrator.",

  "configurazione.coinvolgi.quando.titolo": "When does it come into play?",
  "configurazione.coinvolgi.quando.processo": "For which process",
  "configurazione.coinvolgi.quando.fase": "At which moment",
  "configurazione.coinvolgi.quando.allaCreazione": "As soon as the request is created",
  "configurazione.coinvolgi.quando.entrando": 'When the request enters "{phase}"',
  "configurazione.coinvolgi.quando.condizione": "Only if",
  "configurazione.coinvolgi.quando.condizioneAiuto":
    "Optional: without a condition the team is involved for every request.",
  "configurazione.coinvolgi.quando.richieste": "requests",
  "configurazione.coinvolgi.quando.nessunProcesso":
    'There is no process for requests yet: create one from "Processes".',

  "configurazione.coinvolgi.cosa.titolo": "What must the team do?",
  "configurazione.coinvolgi.cosa.parere": "Give an opinion",
  "configurazione.coinvolgi.cosa.parereAiuto":
    "The team fills in a questionnaire and decides the outcome. The starting questionnaire is minimal: you edit it afterwards.",
  "configurazione.coinvolgi.cosa.obbligatorio": "The opinion is mandatory",
  "configurazione.coinvolgi.cosa.lavoro": "Do some work",
  "configurazione.coinvolgi.cosa.lavoroAiuto":
    "The request opens an impact for the team. When the team accepts it an epic is created in its space, and progress flows back to the request.",

  "configurazione.coinvolgi.conferma.titolo": "Here is what will be written",
  "configurazione.coinvolgi.conferma.scrivi": "Confirm and write",
  "configurazione.coinvolgi.sintesi.intro": "If you confirm, the system writes these things:",
  "configurazione.coinvolgi.sintesi.introFatto": "The system has written these things:",
  "configurazione.coinvolgi.sintesi.teamNuovo": 'new team "{team}", with its own work space',
  "configurazione.coinvolgi.sintesi.teamValutatore":
    'new reviewing team "{team}" (add its people to the group with the same name)',
  "configurazione.coinvolgi.sintesi.tipoObbligatorio": 'new review type "{name}", mandatory',
  "configurazione.coinvolgi.sintesi.tipoFacoltativo": 'new review type "{name}", optional',
  "configurazione.coinvolgi.sintesi.questionario":
    "a starting questionnaire with two questions, which you can change afterwards",
  "configurazione.coinvolgi.sintesi.regola": 'new rule in the "{process}" process: {event} {does}',
  "configurazione.coinvolgi.sintesi.regolaCondizione":
    'new rule in the "{process}" process: {event}, if {condition}, {does}',
  "configurazione.coinvolgi.sintesi.entrando": 'on entering "{phase}"',
  "configurazione.coinvolgi.sintesi.allaCreazione": "as soon as the request is created",
  "configurazione.coinvolgi.sintesi.apreParere": "it opens the opinion",
  "configurazione.coinvolgi.sintesi.creaImpatto": 'it creates the impact for the "{team}" team',
  "configurazione.coinvolgi.sintesi.e": " and ",
  "configurazione.coinvolgi.sintesi.versione": 'new version {n} of the "{process}" process',
  "configurazione.coinvolgi.sintesi.gruppoVuoto":
    'The "{team}" group is new and has no people: add them from People, otherwise nobody will be able to give the opinion.',
  "configurazione.coinvolgi.sintesi.avviate":
    "Requests already started stay on their version of the process: the rule applies to new ones.",

  "configurazione.coinvolgi.fatto.titolo": 'The "{team}" team is involved',
  "configurazione.coinvolgi.fatto.vediRegola": "See the rule",
  "configurazione.coinvolgi.fatto.modificaQuestionario": "Edit the questionnaire",
  "configurazione.coinvolgi.fatto.altro": "Involve another team",
} satisfies Translation<typeof it>;
