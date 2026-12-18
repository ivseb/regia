// Il lavoro dello sviluppatore nella pagina di una story: «Ho finito», «Registra ore», criteri di accettazione.
import type { Source } from "../types";

export default {
  "work.vista.finito": "Ho finito: {label}",
  "work.vista.chiRivede": "La rivede: {who}",
  "work.vista.chiRivedeChiPuo": "La rivede chi ha il permesso di chiuderla o rimandarla indietro.",
  "work.vista.altro": "Altro",
  "work.vista.altroLabel": "Altro: altre azioni sul lavoro",
  "work.vista.inviata": "Passata a «{phase}». La rivede: {who}.",
  "work.vista.inviataNessuno": "Passata a «{phase}». La rivede chi può chiuderla o rimandarla indietro.",
  "work.vista.oreTitolo": "Ore sul lavoro",
  "work.vista.registraOre": "Registra ore",
  "work.vista.oreAnnulla": "Annulla",
  "work.vista.oreSalvate": "Ore registrate.",
  "work.vista.oreTotale": "Ore registrate: {time}",
  "work.vista.oreNessuna": "Nessuna ora registrata",
  "work.vista.criteriInvito":
    "Nessun criterio scritto. Scrivi come si capisce che la story è finita: clicca qui sotto.",
  "work.vista.criteriVuoti": "Nessun criterio scritto.",
} satisfies Source;
