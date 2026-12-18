// Installazioni e versioni di un'applicazione (pages/devsecops/Installations.tsx): dove risponde ogni
// servizio, se è esposto, chi ha autorizzato la versione che gira, e che cosa è stato pubblicato.
import type { Source } from "../types";

export default {
  "environments.installazioni.titolo": "Installazioni",
  "environments.installazioni.aside": "un servizio in un ambiente",
  "environments.installazioni.nessuna":
    "Non risulta installata da nessuna parte. Le installazioni nascono dai deploy; se nessuna pipeline li dichiara, puoi scriverle tu.",
  "environments.installazioni.aggiungi": "Aggiungi un'installazione",
  "environments.installazioni.gira": "{version} dal {day}",
  "environments.installazioni.girava": "{version}, fino al {day}",
  "environments.installazioni.a_mano": "dichiarata a mano",
  "environments.installazioni.ignorato": "ambiente ignorato",
  "environments.installazioni.ignorato_title":
    "L'ambiente è segnato «da ignorare»: questa installazione non entra nella matrice né nei numeri.",
  "environments.installazioni.produzione": "produzione",
  "environments.installazioni.dismessa": "Dismessa",
  "environments.installazioni.dismessa_da": "Dismessa il {day} da {nome}: {motivo}",
  "environments.installazioni.senza_indirizzo": "indirizzo non indicato",
  "environments.installazioni.change": "change {number}",
  "environments.installazioni.approvata": "approvata da {nome}",
  "environments.installazioni.chiesta": "chiesta da {nome}",
  "environments.installazioni.modifica": "Modifica",
  "environments.installazioni.dismetti": "Qui non gira più",
  "environments.installazioni.riattiva": "Riattiva",
  "environments.installazioni.motivo": "Perché qui non gira più",
  "environments.installazioni.motivo_aiuto":
    "La versione esce dai numeri di questo ambiente. Se arriva un deploy nuovo, l'installazione torna attiva da sola.",
  "environments.installazioni.conferma_dismetti": "Conferma: qui non gira più",
  "environments.installazioni.servizio": "Servizio",
  "environments.installazioni.ambiente": "Ambiente",
  "environments.installazioni.ambiente_aiuto": "Uno già noto o un nome nuovo.",
  "environments.installazioni.versione": "Versione che ci gira",
  "environments.installazioni.indirizzo": "Indirizzo",
  "environments.installazioni.esposizione": "Esposizione",
  "environments.installazioni.esposizione_aiuto":
    "Se è su Internet, le vulnerabilità del servizio hanno scadenze più corte.",
  "environments.installazioni.esposizione.ignota": "Non indicata",
  "environments.installazioni.esposizione.internal": "Solo rete interna",
  "environments.installazioni.esposizione.internet": "Su Internet",
  "environments.installazioni.nota": "Nota",
  "environments.installazioni.salva": "Salva",
  "environments.installazioni.annulla": "Annulla",
  "environments.installazioni.senza_ruolo": "Le gestisce chi ha il ruolo «Release manager». Può concederlo {nomi}.",
  "environments.installazioni.amministratore": "l'amministratore",
  "environments.versioni.titolo": "Versioni",
  "environments.versioni.aside": "che cosa è stato pubblicato, e dove gira",
  "environments.versioni.nessuna": "Nessuna versione pubblicata finora.",
  "environments.versioni.gira_in": "gira in {ambienti}",
  "environments.versioni.non_gira": "non gira da nessuna parte",
  "environments.versioni.tutte": "Tutti i rilasci dell'applicazione",
} satisfies Source;
