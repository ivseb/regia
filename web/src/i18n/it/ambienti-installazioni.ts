// Installazioni e versioni di un'applicazione (pages/devsecops/Installations.tsx): dove risponde ogni
// servizio, se è esposto, chi ha autorizzato la versione che gira, e che cosa è stato pubblicato.
import type { Source } from "../types";

export default {
  "ambienti.installazioni.titolo": "Installazioni",
  "ambienti.installazioni.aside": "un servizio in un ambiente",
  "ambienti.installazioni.nessuna":
    "Non risulta installata da nessuna parte. Le installazioni nascono dai deploy; se nessuna pipeline li dichiara, puoi scriverle tu.",
  "ambienti.installazioni.aggiungi": "Aggiungi un'installazione",
  "ambienti.installazioni.gira": "{version} dal {day}",
  "ambienti.installazioni.girava": "{version}, fino al {day}",
  "ambienti.installazioni.a_mano": "dichiarata a mano",
  "ambienti.installazioni.ignorato": "ambiente ignorato",
  "ambienti.installazioni.ignorato_title":
    "L'ambiente è segnato «da ignorare»: questa installazione non entra nella matrice né nei numeri.",
  "ambienti.installazioni.produzione": "produzione",
  "ambienti.installazioni.dismessa": "Dismessa",
  "ambienti.installazioni.dismessa_da": "Dismessa il {day} da {nome}: {motivo}",
  "ambienti.installazioni.senza_indirizzo": "indirizzo non indicato",
  "ambienti.installazioni.change": "change {number}",
  "ambienti.installazioni.approvata": "approvata da {nome}",
  "ambienti.installazioni.chiesta": "chiesta da {nome}",
  "ambienti.installazioni.modifica": "Modifica",
  "ambienti.installazioni.dismetti": "Qui non gira più",
  "ambienti.installazioni.riattiva": "Riattiva",
  "ambienti.installazioni.motivo": "Perché qui non gira più",
  "ambienti.installazioni.motivo_aiuto":
    "La versione esce dai numeri di questo ambiente. Se arriva un deploy nuovo, l'installazione torna attiva da sola.",
  "ambienti.installazioni.conferma_dismetti": "Conferma: qui non gira più",
  "ambienti.installazioni.servizio": "Servizio",
  "ambienti.installazioni.ambiente": "Ambiente",
  "ambienti.installazioni.ambiente_aiuto": "Uno già noto o un nome nuovo.",
  "ambienti.installazioni.versione": "Versione che ci gira",
  "ambienti.installazioni.indirizzo": "Indirizzo",
  "ambienti.installazioni.esposizione": "Esposizione",
  "ambienti.installazioni.esposizione_aiuto":
    "Se è su Internet, le vulnerabilità del servizio hanno scadenze più corte.",
  "ambienti.installazioni.esposizione.ignota": "Non indicata",
  "ambienti.installazioni.esposizione.internal": "Solo rete interna",
  "ambienti.installazioni.esposizione.internet": "Su Internet",
  "ambienti.installazioni.nota": "Nota",
  "ambienti.installazioni.salva": "Salva",
  "ambienti.installazioni.annulla": "Annulla",
  "ambienti.installazioni.senza_ruolo": "Le gestisce chi ha il ruolo «Release manager». Può concederlo {nomi}.",
  "ambienti.installazioni.amministratore": "l'amministratore",
  "ambienti.versioni.titolo": "Versioni",
  "ambienti.versioni.aside": "che cosa è stato pubblicato, e dove gira",
  "ambienti.versioni.nessuna": "Nessuna versione pubblicata finora.",
  "ambienti.versioni.gira_in": "gira in {ambienti}",
  "ambienti.versioni.non_gira": "non gira da nessuna parte",
  "ambienti.versioni.tutte": "Tutti i rilasci dell'applicazione",
} satisfies Source;
