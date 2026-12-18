// Shell refinements: neutral wording without the DORA regime, portal, filters, teams. Keys "shell.ritocchi.".
import type { Translation } from "../types";
import type it from "../it/shell-ritocchi";

export default {
  "shell.ritocchi.funzioneCritica": "Supports an essential or important function",
  "shell.ritocchi.fornitoreCritico": "Critical provider: {critical_reason}",
  "shell.ritocchi.funzioneCriticaDurata": "Essential or important function: SLA duration",
  "shell.ritocchi.siSommaAlFattore": "Adds to the essential-function factor: the two multiply.",
  "shell.ritocchi.vulnExample":
    "on a critical application: {base} · with an essential function: {dora} · essential function and exposed: {both} · exposed only: {exposed}",
  "shell.ritocchi.nonPuoiCreareRichieste":
    "You cannot create requests with your role. If you need to, ask the organisation's administrator.",
  "shell.ritocchi.portale.serveNota": "To defer, reject or add conditions, write the note.",
  "shell.ritocchi.portale.soloLettura.title": "Your role cannot open requests",
  "shell.ritocchi.portale.soloLettura.testo":
    "With the Reader role you can look but not open requests from the portal. To do so, ask the organisation's administrator to change your role. If someone asked you to decide on a request, it will appear below, under \"To decide\": if you don't see it, nothing is waiting for you.",
  "shell.ritocchi.team.soloReferente": "lead only",
} satisfies Translation<typeof it>;
