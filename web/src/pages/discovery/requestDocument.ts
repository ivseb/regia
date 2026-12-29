import { useQuery } from "@tanstack/react-query";
import {
  discoveryDocumentApi,
  type DocumentApp,
  type DocumentPart,
  type DocumentView,
} from "../../api/discoveryDocumentApi";
import type itCatalog from "../../i18n/it/discovery-paper";
import type itRequest from "../../i18n/it/discovery-request";
import { useT } from "../../i18n/react";
import type { Params } from "../../i18n/types";
import type { Change, Desk } from "./model";

type Suffix<T> = T extends `discovery.paper.${infer K}` ? K : never;
export type PaperLabel = Suffix<keyof typeof itCatalog>;
/** I testi del documento scritto dall'AI. */
export function usePaper() {
  const t = useT();
  return (k: PaperLabel, p?: Params) => t(("discovery.paper." + k) as keyof typeof itCatalog, p);
}

type RqLabel = Suffix2<keyof typeof itRequest>;
type Suffix2<T> = T extends `discovery.request.${infer K}` ? K : never;
/** I testi della richiesta che nasce da una bozza. */
export function useRq() {
  const t = useT();
  return (k: RqLabel, p?: Params) => t(("discovery.request." + k) as keyof typeof itRequest, p);
}

/** Il documento si rilegge quando cambia la Discovery o finisce un aggiornamento. */
export function useRequestDocument(d: Desk) {
  const { id, rev } = d.view.space;
  const { document } = d.view;
  return useQuery<DocumentView>({
    queryKey: ["discovery", d.tenant, d.member, id, "document", rev, document.state, document.rev],
    queryFn: ({ signal }) => discoveryDocumentApi.get(id, signal),
    placeholderData: (old) => old,
    gcTime: 0,
    retry: false,
  });
}

type Piece = {
  key?: string;
  title?: string;
  text?: string;
  before?: string;
  piece?: string;
  app?: Partial<DocumentApp>;
  request?: string;
};
export const documentChange = (act: "part" | "app" | "drop" | "restore" | "request", document: Piece = {}): Change => ({
  action: "document_" + act,
  document,
});

const written = ["summary", "scope", "areas", "settled", "times", "decide", "later", "goals"] as const;
/** Il nome di una parte: quello scritto da chi l'ha aggiunta, o quello della sua chiave. */
export function partTitle(t: ReturnType<typeof usePaper>, p: Pick<DocumentPart, "key" | "title">) {
  const key = written.find((k) => k === p.key);
  return p.title || (key ? t(`part.${key}`) : p.key);
}
