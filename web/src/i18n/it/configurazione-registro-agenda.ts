// Registro di audit: etichette delle azioni dell'agenda prenotabile degli organi (finestre e prenotazioni).
import type { Source } from "../types";

export default {
  "configurazione.audit.action.governance.slot.publish": "Finestre di un organo pubblicate",
  "configurazione.audit.action.governance.slot.cancel": "Finestra di un organo annullata",
  "configurazione.audit.action.governance.slot.move": "Finestra di un organo spostata",
  "configurazione.audit.action.governance.booking.create": "Finestra di un organo prenotata",
  "configurazione.audit.action.governance.booking.cancel": "Prenotazione di una finestra annullata",
  "configurazione.audit.action.governance.booking.promise": "Data dell'esito promessa dall'organo",
  "configurazione.audit.action.governance.booking.deliver": "Esito dell'organo consegnato",
} satisfies Source;
