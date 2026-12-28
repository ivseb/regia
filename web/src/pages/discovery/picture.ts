import type { PictureChoice } from "../../api/discoveryAssistantApi";
import type itCatalog from "../../i18n/it/discovery-picture";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import type { Change, Desk } from "./model";

type Suffix<T> = T extends `discovery.picture.${infer K}` ? K : never;
export type PictureLabel = Suffix<keyof typeof itCatalog>;
/** I testi del quadro. */
export function useP() {
  const t = useT();
  return (k: PictureLabel, p?: Params) => t(("discovery.picture." + k) as keyof typeof itCatalog, p);
}

type Act = "mark" | "decide" | "ask" | "use";
export const pictureChange = (act: Act, picture: PictureChoice): Change => ({ action: "picture_" + act, picture });

export const hasPicture = (d: Desk) => !!d.view.picture.built;
/** Dove stanno argomenti, piste e note: nella prima pagina, o sotto il documento da quando c'è un quadro. */
export const workPage = (d: Desk) => (hasPicture(d) ? "document" : "home");
