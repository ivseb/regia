// "Edit the release" of an asset: replace the change and the request until no item is out
// (pages/devsecops/RilascioAsset.tsx; server: devsecops/assetplans.go).
import type { Source } from "../types";

export default {
  "pannelli.ril.asset.richiesta_attuale": "Request {key} {title}",
  "pannelli.ril.asset.change_bloccato": "Part of the release is already out: the change can no longer be replaced.",
  "pannelli.ril.asset.cambia_change": "Change the change or the request",
  "pannelli.ril.asset.cambia_change_nota":
    "The new change applies to all items not yet out. If you only give the request, it is linked to the current change.",
  "pannelli.ril.asset.cambia_change_no": "Keep the current change",
} satisfies Source;
