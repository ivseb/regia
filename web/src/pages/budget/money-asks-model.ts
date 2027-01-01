import type { MoneyAsk } from "../../api/moneyAskApi";

/** Il motivo sta in mezzo ad altre frasi: i messaggi del server non hanno sempre il punto. */
export const asSentence = (text: string) =>
  /[.!?…]$/.test(text.trim()) || !text.trim() ? text.trim() : `${text.trim()}.`;

/** Le domande da mostrare: quelle aperte, o l'ultima decisa. Una ritirata non dice più niente a nessuno. */
export function asksToShow(items: MoneyAsk[]): MoneyAsk[] {
  const open = items.filter((a) => a.status === "to_send" || a.status === "submitted");
  if (open.length > 0) return open;
  return items[0] && items[0].status !== "withdrawn" ? [items[0]] : [];
}
