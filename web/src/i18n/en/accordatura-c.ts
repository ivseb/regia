// Tuning C: usability touches for the portal, To do, Activity, team work, documents, guide and sign-in.
import type { Translation } from "../types";
import type it from "../it/accordatura-c";

export default {
  // Portal: "Review and send"
  "accordatura.c.portale.nonIndicata": "not given",
  "accordatura.c.portale.mancano": "Missing: {cosa}.",
  "accordatura.c.portale.chiLaRiceve": "Whoever receives it will have to ask you.",
  "accordatura.c.portale.completa": "Complete it",
  "accordatura.c.portale.inviaLoStesso": "Send anyway",

  // To do
  "accordatura.c.dafare.sei": "You are: {roles}",
  "accordatura.c.dafare.mostra": "show",
  "accordatura.c.dafare.nascondi": "Hide",
  "accordatura.c.dafare.accessiAParte":
    'This is a separate section: it is not part of the "things are waiting for you" count above.',
  "accordatura.c.dafare.esito.approve": "Approve: if everyone approves, the request moves to “{phase}”.",
  "accordatura.c.dafare.esito.approveStay": "Approve: the request stays in its current phase.",
  "accordatura.c.dafare.esito.conditions":
    "With conditions: the request moves to “{phase}” and the conditions are still to be met.",
  "accordatura.c.dafare.esito.defer":
    "Defer: the request goes back to “{phase}” and whoever follows it receives your reason.",
  "accordatura.c.dafare.esito.deferStay":
    "Defer: the request stays in its current phase and whoever follows it receives your reason.",
  "accordatura.c.dafare.esito.reject":
    "Reject: the request moves to “{phase}” and whoever follows it receives your reason.",
  "accordatura.c.dafare.esito.rejectStay":
    "Reject: the request stays in its current phase and whoever follows it receives your reason.",

  // Activity
  "accordatura.c.attivita.intro":
    "Notices about what is happening around you. Those that match something still waiting for your action carry an “It's in To do” link: that is where you act.",
  "accordatura.c.attivita.inDaFare": "It's in To do",

  // Backlog and sprints
  "accordatura.c.backlog.avvioBloccato":
    "Can't start: the space already has an active sprint, “{sprint}”. Close it first.",

  // Board
  "accordatura.c.board.annulla": "Undo",
  "accordatura.c.board.annullato": "{key} is back in “{phase}”.",
  "accordatura.c.board.nonAnnullato": "{key} did not go back: {reason}",

  // Documents
  "accordatura.c.documenti.versioneLavoro": "Working version v{version}:",

  // Guide and first start
  "accordatura.c.avvio.vaBene": "{lingua} is fine",
  "accordatura.c.avvio.nonMostrare": "Don't show again",
  "accordatura.c.percorso.fuoriConto": {
    one: "{count} optional or unneeded stop is not in the count",
    other: "{count} optional or unneeded stops are not in the count",
  },

  // Sign-in
  "accordatura.c.login.dimenticata": "Forgot your password? Ask your organization's administrator to reset it.",
} satisfies Translation<typeof it>;
