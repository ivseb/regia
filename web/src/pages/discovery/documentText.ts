import type itCatalog from "../../i18n/it/discovery-document";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";

type Suffix<T> = T extends `discovery.document.${infer K}` ? K : never;
export type DocumentLabel = Suffix<keyof typeof itCatalog>;
/** I testi del documento e delle bozze di richiesta. */
export function useDoc() {
  const t = useT();
  return (k: DocumentLabel, p?: Params) => t(("discovery.document." + k) as keyof typeof itCatalog, p);
}
