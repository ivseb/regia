import type { PictureItem, Reply, TalkChange } from "../../api/discoveryAssistantApi";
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

/** Interrompe una domanda a cui l'AI sta ancora lavorando. */
export const stopChange = (from: Origin): Change => ({ action: "stop", ...from });

/**
 * A che punto è una risposta scritta con parole proprie: l'AI ci lavora, non ce l'ha fatta, aspetta la persona, oppure è
 * salvata ma la voce resta aperta. Niente se è chiusa.
 */
export type ReplyState = "running" | "failed" | "ready" | "left";
export function replyState({ item, exchange }: Reply): ReplyState | undefined {
  const { closed, saved, state } = exchange.answer;
  if (closed) return saved?.length && !saved.some((c) => c.on === item) ? "left" : undefined;
  return state ?? "ready";
}
export const replyOn = (replies: Reply[], item: string) => replies.find((r) => r.item === item && replyState(r));

/** La voce ha una risposta da seguire: l'AI ci lavora o tocca alla persona. */
export const hasReply = (replies: Reply[], item: string) => {
  const reply = replyOn(replies, item);
  return !!reply && replyState(reply) !== "left";
};

/** Le voci ancora aperte, fuori da quelle che si stanno guardando, su cui c'è una risposta da seguire. */
export function repliesElsewhere(replies: Reply[], items: PictureItem[], front: string[]) {
  return replies.flatMap((r) => {
    const state = replyState(r);
    const item = items.find((x) => x.id === r.item && x.mark !== "done" && x.mark !== "dropped");
    return item && state && state !== "left" && !front.includes(r.item) ? [{ item, state }] : [];
  });
}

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
