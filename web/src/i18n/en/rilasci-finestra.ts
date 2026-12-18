// A release's window (pages/devsecops/ReleaseWindow.tsx, ReleaseWindowFields.tsx; server: devsecops/release_window.go).
import type { Source } from "../types";

export default {
  "rilasci.finestra.stesso_giorno": "{giorno}, {da}–{a}",
  "rilasci.finestra.dalle": "{giorno}, from {ora}",
  "rilasci.finestra.piu_giorni": "from {da} to {a}",
  "rilasci.finestra.dal_change": "(window of change {change})",
  "rilasci.finestra.etichetta": "Window",
  "rilasci.finestra.inizio": "Window start",
  "rilasci.finestra.fine": "Window end",
  "rilasci.finestra.aiuto":
    "Optional. If the release has a change with its window filled in, the change's window applies.",
  "rilasci.finestra.nessuna": "The time of the release is not written yet.",
  "rilasci.finestra.nessuna_change":
    "The time of the release is not written yet: fill in the window in change {change}.",
  "rilasci.finestra.nessuna_modifica": "The time of the release is not written yet: set it with «Edit the release».",
  "rilasci.finestra.compila_change": "Fill in the window in the change",
  "rilasci.calendario.rilascio": "Release {nome} {versione}",
  "rilasci.calendario.titolo_rilascio": "Release {nome} {versione}: {quando}{change}",
  "rilasci.calendario.nuovo": "Plan a release",
  "rilasci.calendario.nuovo_giorno": "Plan a release on {giorno}",
  "rilasci.calendario.senza_finestra": "no time set",
} satisfies Source;
