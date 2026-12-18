// «Modifica il rilascio» di un asset: cambiare il change e la richiesta finché nessuna voce è uscita
// (pages/devsecops/AssetRelease.tsx; server: devsecops/assetplans.go).
import type { Source } from "../types";

export default {
  "panels.rel.asset.current_request": "Richiesta {key} {title}",
  "panels.rel.asset.change_blocked": "Una parte del rilascio è già uscita: il change non si cambia più.",
  "panels.rel.asset.change_the_change": "Cambia il change o la richiesta",
  "panels.rel.asset.change_the_change_note":
    "Il nuovo change passa a tutte le voci non ancora uscite. Se indichi solo la richiesta, si collega al change di adesso.",
  "panels.rel.asset.change_the_change_no": "Tieni il change di adesso",
} satisfies Source;
