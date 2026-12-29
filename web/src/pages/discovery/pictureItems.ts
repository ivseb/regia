import type { PictureItem } from "../../api/discoveryAssistantApi";

/** I quattro numeri in cima al quadro: tre cose da fare e ciò che si sa già. */
export const pictureGroups = ["decide", "confirm", "ask", "known"] as const;
export type PictureGroup = (typeof pictureGroups)[number];

/** Una riga dell'elenco: una voce sola, le domande per una persona o i fatti di un argomento. */
export type Entry = { id: string; title: string; items: PictureItem[]; done: boolean; fresh: boolean };

/** Una voce è a posto quando una persona ha risposto e non c'è una versione nuova da guardare. */
const settled = (x: PictureItem) => !!x.mark && !x.newer;

const entry = (id: string, title: string, items: PictureItem[], done = false): Entry => ({
  id,
  title,
  items,
  done,
  fresh: !done && items.some((x) => x.new && !x.mark),
});

/** Una deduzione che una persona ha confermato si sa, come un fatto. */
const confirmed = (x: PictureItem) => x.kind === "insight" && (x.mark === "kept" || x.mark === "done");

function gathered(items: PictureItem[], key: (x: PictureItem) => string): [string, PictureItem[]][] {
  const out = new Map<string, PictureItem[]>();
  for (const x of items) out.set(key(x), [...(out.get(key(x)) ?? []), x]);
  return [...out];
}

const whoKey = (x: PictureItem) => (x.who ?? "").trim().toLowerCase();

/** Le domande raccolte per persona: a ognuno si manda un messaggio solo. Quelle senza un nome vanno in fondo. */
function byPerson(items: PictureItem[], done: boolean): Entry[] {
  return gathered(items, whoKey)
    .sort(([a], [b]) => Number(!a) - Number(!b))
    .map(([who, list]) => entry(`${done ? "asked" : "who"}:${who}`, (list[0].who ?? "").trim(), list, done));
}

/** Le voci del quadro divise fra i quattro numeri; in ogni gruppo prima ciò che aspetta una persona, poi il resto. */
export function pictureEntries(items: PictureItem[]): Record<PictureGroup, Entry[]> {
  const single = (kind: PictureItem["kind"]) =>
    items
      .filter((x) => x.kind === kind)
      .map((x) => entry(x.id, x.text, [x], settled(x)))
      .sort((a, b) => Number(a.done) - Number(b.done));
  const gaps = items.filter((x) => x.kind === "gap");
  const known = items.filter((x) => (x.kind === "known" && x.mark !== "dropped") || confirmed(x));
  return {
    decide: single("conflict").filter((x) => x.items[0].mark !== "dropped"),
    confirm: single("insight"),
    ask: [
      ...byPerson(
        gaps.filter((x) => !x.mark),
        false,
      ),
      ...byPerson(
        gaps.filter((x) => x.mark === "asked"),
        true,
      ),
      ...gaps.filter((x) => x.mark === "done" || x.mark === "dropped").map((x) => entry(x.id, x.text, [x], true)),
    ],
    known: gathered(known, (x) => x.area).map(([area, list]) => entry("area:" + area, area, list)),
  };
}

/** Quante voci aspettano ancora, o quante se ne sanno. */
export const countOf = (entries: Entry[]) => entries.filter((x) => !x.done).reduce((n, x) => n + x.items.length, 0);

/** Da dove si comincia: il primo gruppo che ha qualcosa da fare, altrimenti ciò che si sa. */
export const firstGroup = (all: Record<PictureGroup, Entry[]>): PictureGroup =>
  pictureGroups.find((k) => k !== "known" && countOf(all[k]) > 0) ?? "known";

/** La riga in cui si trova una voce del quadro. */
export const entryWith = (entries: Entry[], item: string) => entries.find((x) => x.items.some((y) => y.id === item));

/** La voce che si apre dopo averne chiusa una: quella sotto, o la prima rimasta. */
export function nextEntry(entries: Entry[], id: string): string | undefined {
  const open = entries.filter((x) => !x.done);
  const at = open.findIndex((x) => x.id === id);
  return (open[at + 1] ?? open.find((x) => x.id !== id))?.id;
}
