// Installazioni e versioni di un'applicazione (pages/devsecops/Installations.tsx): dove risponde ogni
// servizio, se è esposto, chi ha autorizzato la versione che gira, e che cosa è stato pubblicato.
import type { Source } from "../types";

export default {
  "environments.installazioni.titolo": "Installazioni",
  "environments.installazioni.aside": "un servizio in un ambiente",
  "environments.installazioni.nessuna":
    "Non risulta installata da nessuna parte. Le installazioni nascono dai deploy; se nessuna pipeline li dichiara, puoi scriverle tu.",
  "environments.installazioni.add": "Aggiungi un'installazione",
  "environments.installazioni.gira": "{version} dal {day}",
  "environments.installazioni.ran": "{version}, fino al {day}",
  "environments.installazioni.a_mano": "dichiarata a mano",
  "environments.installazioni.ignored": "ambiente ignorato",
  "environments.installazioni.ignored_title":
    "L'ambiente è segnato «da ignorare»: questa installazione non entra nella matrice né nei numeri.",
  "environments.installazioni.produzione": "produzione",
  "environments.installazioni.decommissioned": "Dismessa",
  "environments.installazioni.decommissioned_by": "Dismessa il {day} da {nome}: {motivo}",
  "environments.installazioni.no_address": "indirizzo non indicato",
  "environments.installazioni.change": "change {number}",
  "environments.installazioni.approvata": "approvata da {nome}",
  "environments.installazioni.chiesta": "chiesta da {nome}",
  "environments.installazioni.modifica": "Modifica",
  "environments.installazioni.decommission": "Qui non gira più",
  "environments.installazioni.reactivate": "Riattiva",
  "environments.installazioni.motivo": "Perché qui non gira più",
  "environments.installazioni.reason_help":
    "La versione esce dai numeri di questo ambiente. Se arriva un deploy nuovo, l'installazione torna attiva da sola.",
  "environments.installazioni.confirm_decommission": "Conferma: qui non gira più",
  "environments.installazioni.servizio": "Servizio",
  "environments.installazioni.ambiente": "Ambiente",
  "environments.installazioni.environment_help": "Uno già noto o un nome nuovo.",
  "environments.installazioni.versione": "Versione che ci gira",
  "environments.installazioni.indirizzo": "Indirizzo",
  "environments.installazioni.esposizione": "Esposizione",
  "environments.installazioni.exposure_help":
    "Se è su Internet, le vulnerabilità del servizio hanno scadenze più corte.",
  "environments.installazioni.esposizione.ignota": "Non indicata",
  "environments.installazioni.esposizione.internal": "Solo rete interna",
  "environments.installazioni.esposizione.internet": "Su Internet",
  "environments.installazioni.nota": "Nota",
  "environments.installazioni.salva": "Salva",
  "environments.installazioni.annulla": "Annulla",
  "environments.installazioni.no_role": "Le gestisce chi ha il ruolo «Release manager». Può concederlo {nomi}.",
  "environments.installazioni.amministratore": "l'amministratore",
  "environments.versioni.titolo": "Versioni",
  "environments.versioni.aside": "che cosa è stato pubblicato, e dove gira",
  "environments.versioni.nessuna": "Nessuna versione pubblicata finora.",
  "environments.versioni.runs_in": "gira in {ambienti}",
  "environments.versioni.does_not_run": "non gira da nessuna parte",
  "environments.versioni.tutte": "Tutti i rilasci dell'applicazione",
} satisfies Source;
