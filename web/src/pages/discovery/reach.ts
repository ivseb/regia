import { useQuery } from "@tanstack/react-query";
import type { Reach } from "../../api/discoveryAssistantApi";
import type itCatalog from "../../i18n/it/discovery-reach";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import { canLookInCode } from "./assistant";
import { send, type Desk } from "./model";

type Suffix<T> = T extends `discovery.reach.${infer K}` ? K : never;
/** I testi di «Dove tocca questo lavoro». */
export function useR() {
  const t = useT();
  return (k: Suffix<keyof typeof itCatalog>, p?: Params) => t(("discovery.reach." + k) as keyof typeof itCatalog, p);
}
/** Si può chiedere se ci sono i collegamenti di Architettura e almeno un repository da leggere. */
export const canFollow = (d: Desk) => canLookInCode(d) && d.view.architecture;

/** Le applicazioni che si guarderanno, prima di chiedere niente al servizio AI. */
export function useReachPreview(d: Desk, starts: string[]) {
  return useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, "reach", ...starts],
    enabled: starts.length > 0,
    queryFn: ({ signal }) =>
      send<Reach>(d, { action: "context", kind: "reach", text: "reach", selected: starts }, false, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
}
