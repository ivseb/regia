// Traduzione inglese di it/shell-adjustments.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/shell-adjustments";

export default {
  "shell.tweaks.criticalFunction": "Supports an essential or important function",
  "shell.tweaks.criticalSupplier": "Critical provider: {critical_reason}",
  "shell.tweaks.criticalFunctionDuration": "Essential or important function: SLA duration",
  "shell.tweaks.addedToFactor": "Adds to the essential-function factor: the two multiply.",
  "shell.tweaks.vulnExample":
    "on a critical application: {base} · with an essential function: {dora} · essential function and exposed: {both} · exposed only: {exposed}",
  "shell.tweaks.cannotCreateRequests":
    "You cannot create requests with your role. If you need to, ask the organisation's administrator.",
  "shell.tweaks.portale.noteNeeded": "To defer, reject or add conditions, write the note.",
  "shell.tweaks.portale.viewOnly.title": "Your role cannot open requests",
  "shell.tweaks.portale.viewOnly.testo":
    "With the Reader role you can look but not open requests from the portal. To do so, ask the organisation's administrator to change your role. If someone asked you to decide on a request, it will appear below, under \"To decide\": if you don't see it, nothing is waiting for you.",
  "shell.tweaks.portale.elsewhere.title": 'Open requests from "New request"',
  "shell.tweaks.portale.elsewhere.testo":
    'The portal is for people who do not work in Regia every day. You open requests from Demand and follow them there. If someone asked you to decide on a request, it appears below, under "To decide".',
  "shell.tweaks.team.onlyContact": "lead only",
} satisfies Translation<typeof it>;
