import type itCatalog from "../../i18n/it/discovery-talk";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import type { TalkLabel } from "./talk";

/** I testi di ciò che si decide parlando. */
export function useTalkText() {
  const t = useT();
  return (k: TalkLabel, p?: Params) => t(("discovery.talk." + k) as keyof typeof itCatalog, p);
}
