// «Modifica il rilascio» di un asset: cambiare il change e la richiesta finché nessuna voce è uscita
// (pages/devsecops/RilascioAsset.tsx; server: devsecops/assetplans.go).
import type { Source } from "../types";

export default {
  "pannelli.ril.asset.richiesta_attuale": "Richiesta {key} {title}",
  "pannelli.ril.asset.change_bloccato": "Una parte del rilascio è già uscita: il change non si cambia più.",
  "pannelli.ril.asset.cambia_change": "Cambia il change o la richiesta",
  "pannelli.ril.asset.cambia_change_nota":
    "Il nuovo change passa a tutte le voci non ancora uscite. Se indichi solo la richiesta, si collega al change di adesso.",
  "pannelli.ril.asset.cambia_change_no": "Tieni il change di adesso",
} satisfies Source;
