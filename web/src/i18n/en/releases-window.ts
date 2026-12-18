// Traduzione inglese di it/releases-window.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "releases.finestra.same_day": "{giorno}, {da}–{a}",
  "releases.finestra.dalle": "{giorno}, from {ora}",
  "releases.finestra.more_days": "from {da} to {a}",
  "releases.finestra.dal_change": "(window of change {change})",
  "releases.finestra.etichetta": "Window",
  "releases.finestra.inizio": "Window start",
  "releases.finestra.fine": "Window end",
  "releases.finestra.aiuto":
    "Optional. If the release has a change with its window filled in, the change's window applies.",
  "releases.finestra.nessuna": "The time of the release is not written yet.",
  "releases.finestra.no_change_request":
    "The time of the release is not written yet: fill in the window in change {change}.",
  "releases.finestra.no_change": "The time of the release is not written yet: set it with «Edit the release».",
  "releases.finestra.fill_in_change": "Fill in the window in the change",
  "releases.calendario.rilascio": "Release {nome} {versione}",
  "releases.calendario.release_title": "Release {nome} {versione}: {quando}{change}",
  "releases.calendario.nuovo": "Plan a release",
  "releases.calendario.new_day": "Plan a release on {giorno}",
  "releases.calendario.no_window": "no time set",
} satisfies Source;
