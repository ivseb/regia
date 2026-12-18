// Configurazione → Portale: chi è lo sponsor delle richieste di una voce (verifica di usabilità G17).
import type { Source } from "../types";

export default {
  "configurazione.portale.sponsor.title": "Sponsor",
  "configurazione.portale.sponsor.hint":
    "Lo sponsor sostiene la richiesta e la approva. Senza sponsor, la richiesta si ferma prima dell'approvazione: scegli chi lo indica.",
  "configurazione.portale.sponsor.mode.later": "Lo indica il demand manager",
  "configurazione.portale.sponsor.mode.requester": "Lo indica il richiedente nel modulo",
  "configurazione.portale.sponsor.mode.unit_manager": "Il responsabile dell'unità richiedente",
  "configurazione.portale.sponsor.mode.member": "Sempre la stessa persona",
  "configurazione.portale.sponsor.modeHint.later":
    "Il richiedente legge che lo indicherà il demand manager durante la valutazione.",
  "configurazione.portale.sponsor.modeHint.requester":
    "Nel primo passo il richiedente cerca la persona per nome. Se non la sa, lascia vuoto e lo indica il demand manager.",
  "configurazione.portale.sponsor.modeHint.unit_manager":
    "Vale il responsabile dell'unità scelta nel modulo (Organizzazione → Unità). Senza responsabile, lo indica il demand manager.",
  "configurazione.portale.sponsor.modeHint.member":
    "Adatto quando un solo dirigente approva tutte le richieste di questo tipo.",
  "configurazione.portale.sponsor.person": "Persona che fa da sponsor",
} satisfies Source;
