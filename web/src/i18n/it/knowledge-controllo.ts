// Finestra «Documento controllato»: dopo aver cambiato chi firma su un documento già approvato si propone la nuova revisione (K6). 10/12/2026.
import type { Source } from "../types";

export default {
  "knowledge.control.salvato": "Salvato: le persone sono cambiate.",
  "knowledge.control.servePerFirmare":
    "La versione {version} è già approvata: perché le persone nuove firmino serve una nuova revisione. Puoi avviarla adesso e mandarla subito a chi firma.",
  "knowledge.control.avvia": "Avvia la nuova revisione e invia a chi firma",
  "knowledge.control.piuTardi": "Più tardi",
  "knowledge.control.nonSiPuo": "Non si può avviare una nuova revisione da qui: usa i pulsanti del documento.",
  "knowledge.control.firma.tutti": "Devono firmare tutti.",
  "knowledge.control.firma.uno": "Ne basta uno.",
  "knowledge.control.firma.misto": "Dipende dal passo: in alcuni devono firmare tutti, in altri ne basta uno.",
  "knowledge.control.firma.regola": "Lo dice la regola «Chi approva» dei documenti controllati.",
  "knowledge.control.firma.cambia": "Cambia in Chi approva",
  "knowledge.nonControllato.completo.titolo": "Segnato completo nel piano · pagina non controllata",
  "knowledge.nonControllato.completo.testo":
    "Nel piano documentale del progetto questo documento risulta «Completo»: l'autore l'ha consegnato, ma la pagina non è controllata, quindi non ha una versione approvata. Per farlo approvare, rendilo controllato.",
} satisfies Source;
