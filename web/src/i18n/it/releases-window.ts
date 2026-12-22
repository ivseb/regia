// La finestra di un rilascio (pages/devsecops/ReleaseWindow.tsx, ReleaseWindowFields.tsx; server: devsecops/release_window.go).
import type { Source } from "../types";

export default {
  "releases.finestra.same_day": "{giorno}, {da}–{a}",
  "releases.finestra.dalle": "{giorno}, dalle {ora}",
  "releases.finestra.more_days": "dal {da} al {a}",
  "releases.finestra.dal_change": "(finestra del change {change})",
  "releases.finestra.etichetta": "Finestra",
  "releases.finestra.inizio": "Inizio della finestra",
  "releases.finestra.fine": "Fine della finestra",
  "releases.finestra.aiuto":
    "Facoltativa. Se il rilascio ha un change con la finestra compilata, vale quella del change.",
  "releases.finestra.nessuna": "A che ora esce non è ancora scritto.",
  "releases.finestra.no_change_request":
    "A che ora esce non è ancora scritto: la finestra si compila nel change {change}.",
  "releases.finestra.no_change": "A che ora esce non è ancora scritto: indicala con «Modifica il rilascio».",
  "releases.finestra.fill_in_change": "Compila la finestra nel change",
  // Calendario (pages/change/ChangeCalendar.tsx).
  "releases.calendario.rilascio": "Rilascio {nome} {versione}",
  "releases.calendario.release_title": "Rilascio {nome} {versione}: {quando}{change}",
  "releases.calendario.nuovo": "Pianifica un rilascio",
  "releases.calendario.new_day": "Pianifica un rilascio il {giorno}",
  "releases.calendario.no_window": "senza orario",
} satisfies Source;
