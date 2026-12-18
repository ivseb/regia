// La finestra di un rilascio (pages/devsecops/FinestraRilascio.tsx, CampiFinestra.tsx; server: devsecops/rilasci_finestra.go).
import type { Source } from "../types";

export default {
  "rilasci.finestra.stesso_giorno": "{giorno}, {da}–{a}",
  "rilasci.finestra.dalle": "{giorno}, dalle {ora}",
  "rilasci.finestra.piu_giorni": "dal {da} al {a}",
  "rilasci.finestra.dal_change": "(finestra del change {change})",
  "rilasci.finestra.etichetta": "Finestra",
  "rilasci.finestra.inizio": "Inizio della finestra",
  "rilasci.finestra.fine": "Fine della finestra",
  "rilasci.finestra.aiuto":
    "Facoltativa. Se il rilascio ha un change con la finestra compilata, vale quella del change.",
  "rilasci.finestra.nessuna": "A che ora esce non è ancora scritto.",
  "rilasci.finestra.nessuna_change": "A che ora esce non è ancora scritto: la finestra si compila nel change {change}.",
  "rilasci.finestra.nessuna_modifica": "A che ora esce non è ancora scritto: indicala con «Modifica il rilascio».",
  "rilasci.finestra.compila_change": "Compila la finestra nel change",
  // Calendario (pages/ChangeCalendario.tsx).
  "rilasci.calendario.rilascio": "Rilascio {nome} {versione}",
  "rilasci.calendario.titolo_rilascio": "Rilascio {nome} {versione}: {quando}{change}",
  "rilasci.calendario.nuovo": "Pianifica un rilascio",
  "rilasci.calendario.nuovo_giorno": "Pianifica un rilascio il {giorno}",
  "rilasci.calendario.senza_finestra": "senza orario",
} satisfies Source;
