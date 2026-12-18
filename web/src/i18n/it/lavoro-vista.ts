// Il lavoro dello sviluppatore nella pagina di una story: «Ho finito», «Registra ore», criteri di accettazione.
import type { Source } from "../types";

export default {
  "lavoro.vista.finito": "Ho finito: {label}",
  "lavoro.vista.chiRivede": "La rivede: {who}",
  "lavoro.vista.chiRivedeChiPuo": "La rivede chi ha il permesso di chiuderla o rimandarla indietro.",
  "lavoro.vista.altro": "Altro",
  "lavoro.vista.altroLabel": "Altro: altre azioni sul lavoro",
  "lavoro.vista.inviata": "Passata a «{phase}». La rivede: {who}.",
  "lavoro.vista.inviataNessuno": "Passata a «{phase}». La rivede chi può chiuderla o rimandarla indietro.",
  "lavoro.vista.oreTitolo": "Ore sul lavoro",
  "lavoro.vista.registraOre": "Registra ore",
  "lavoro.vista.oreAnnulla": "Annulla",
  "lavoro.vista.oreSalvate": "Ore registrate.",
  "lavoro.vista.oreTotale": "Ore registrate: {time}",
  "lavoro.vista.oreNessuna": "Nessuna ora registrata",
  "lavoro.vista.criteriInvito":
    "Nessun criterio scritto. Scrivi come si capisce che la story è finita: clicca qui sotto.",
  "lavoro.vista.criteriVuoti": "Nessun criterio scritto.",
} satisfies Source;
