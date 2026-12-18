// The request frozen after it enters the portfolio: the header line and the organisation's choice.
import type { Source } from "../types";

export default {
  "richieste.ferma.line":
    "The request is in the portfolio: only the budget can change. To change the scope, raise a change request on the project.",
  "richieste.ferma.setting.title": "After entering the portfolio",
  "richieste.ferma.setting.check":
    "After it enters the portfolio the request can no longer be edited, except for the budget",
  "richieste.ferma.setting.help":
    "Title, description, fields, demand data and affected areas stay as approved; the scope changes through a change request on the project. Comments, attachments, watchers and roles stay open. Organisation administrators can always edit, and the history records it.",
  "richieste.ferma.setting.saved": "Saved",
} satisfies Source;
