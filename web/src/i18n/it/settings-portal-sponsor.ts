// Configurazione → Portale: chi è lo sponsor delle richieste di una voce.
import type { Source } from "../types";

export default {
  "settings.portale.sponsor.title": "Sponsor",
  "settings.portale.sponsor.hint":
    "Lo sponsor sostiene la richiesta e la approva. Senza sponsor, la richiesta si ferma prima dell'approvazione: scegli chi lo indica.",
  "settings.portale.sponsor.mode.later": "Lo indica il demand manager",
  "settings.portale.sponsor.mode.requester": "Lo indica il richiedente nel modulo",
  "settings.portale.sponsor.mode.unit_manager": "Il responsabile dell'unità richiedente",
  "settings.portale.sponsor.mode.member": "Sempre la stessa persona",
  "settings.portale.sponsor.modeHint.later":
    "Il richiedente legge che lo indicherà il demand manager durante la valutazione.",
  "settings.portale.sponsor.modeHint.requester":
    "Nel primo passo il richiedente cerca la persona per nome. Se non la sa, lascia vuoto e lo indica il demand manager.",
  "settings.portale.sponsor.modeHint.unit_manager":
    "Vale il responsabile dell'unità scelta nel modulo (Organizzazione → Unità) o, se manca o la richiesta è sua, quello dell'unità sopra. Senza nessuno, lo indica il demand manager.",
  "settings.portale.sponsor.modeHint.member":
    "Adatto quando un solo dirigente approva tutte le richieste di questo tipo.",
  "settings.portale.sponsor.person": "Persona che fa da sponsor",
} satisfies Source;
