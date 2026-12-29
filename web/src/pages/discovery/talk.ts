import type { PictureItem, TalkChange } from "../../api/discoveryAssistantApi";
import type itCatalog from "../../i18n/it/discovery-talk";
import type { Params } from "../../i18n/types";
import type { Change, Desk } from "./model";

type Suffix<T> = T extends `discovery.talk.${infer K}` ? K : never;
export type TalkLabel = Suffix<keyof typeof itCatalog>;

/** Da quale risposta dell'assistente vengono le modifiche; senza, le ha scritte la persona da sé. */
export type Origin = { chat: string; seq: number };
export const talkChange = (changes: TalkChange[], from?: Origin): Change => ({
  action: "talk",
  talk: { ...from, changes },
});
export const dropDraft = (from: Origin): Change => ({ action: "talk_drop", talk: from });

/** La modifica che corrisponde a una risposta salvata parola per parola. */
export function plainAnswerTo(item: PictureItem, text: string): TalkChange {
  const does = { conflict: "decide", gap: "answer", insight: "correct", known: "correct" } as const;
  return { do: does[item.kind], on: item.id, title: item.text, text };
}

/** Come si chiama una modifica per chi la legge. */
export function changeLabel(c: TalkChange, items: PictureItem[]): [TalkLabel, Params?] {
  if (c.do === "decide") return [c.was ? "do.redecide" : c.on ? "do.decide" : "do.new"];
  if (c.do === "answer") return c.who ? ["do.answerBy", { who: c.who }] : ["do.answer"];
  if (c.do === "ask") return c.who ? ["do.askTo", { who: c.who }] : ["do.ask"];
  if (c.do === "reject") return [items.find((x) => x.id === c.on)?.kind === "gap" ? "do.unneeded" : "do.reject"];
  return [`do.${c.do}`];
}

/** Un punto di cui si può scegliere di parlare: una voce del quadro o una decisione già presa. */
export type Point = { id: string; text: string };
export function pointsOf(d: Desk): Point[] {
  const rank = { conflict: 0, insight: 1, gap: 2, known: 3 };
  const items = d.view.picture.items
    .filter((x) => x.mark !== "dropped" && !(x.kind === "conflict" && x.mark === "done"))
    .sort((a, b) => rank[a.kind] - rank[b.kind]);
  return [...items, ...d.view.decisions.map((x) => ({ id: x.id, text: x.question }))].map(({ id, text }) => ({
    id,
    text,
  }));
}
/** I punti che contengono tutte le parole cercate. */
export function findPoints(points: Point[], text: string): Point[] {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return points.filter((p) => words.every((w) => p.text.toLowerCase().includes(w)));
}
