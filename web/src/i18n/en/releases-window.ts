// Traduzione inglese di it/releases-window.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "releases.finestra.stesso_giorno": "{giorno}, {da}–{a}",
  "releases.finestra.dalle": "{giorno}, from {ora}",
  "releases.finestra.piu_giorni": "from {da} to {a}",
  "releases.finestra.dal_change": "(window of change {change})",
  "releases.finestra.etichetta": "Window",
  "releases.finestra.inizio": "Window start",
  "releases.finestra.fine": "Window end",
  "releases.finestra.aiuto":
    "Optional. If the release has a change with its window filled in, the change's window applies.",
  "releases.finestra.nessuna": "The time of the release is not written yet.",
  "releases.finestra.nessuna_change":
    "The time of the release is not written yet: fill in the window in change {change}.",
  "releases.finestra.nessuna_modifica": "The time of the release is not written yet: set it with «Edit the release».",
  "releases.finestra.compila_change": "Fill in the window in the change",
  "releases.calendario.rilascio": "Release {nome} {versione}",
  "releases.calendario.titolo_rilascio": "Release {nome} {versione}: {quando}{change}",
  "releases.calendario.nuovo": "Plan a release",
  "releases.calendario.nuovo_giorno": "Plan a release on {giorno}",
  "releases.calendario.senza_finestra": "no time set",
} satisfies Source;
