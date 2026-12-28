import type { Lead, LeadState, Material, Need, Topic, TopicState } from "../../api/discoveryNotebookApi";

const DAY = 86400000;
/** Dopo quanti giorni una risposta che non arriva va ricordata. */
export const WAIT_DAYS = 5;

export type Meeting = { id: string; title: string; people: string; heldAt: string; questions: number };
export type TodayItem =
  | { kind: "meeting"; id: string; meeting: Meeting; when: "today" | "tomorrow" }
  | { kind: "notes"; id: string; meeting: Meeting }
  | { kind: "waiting"; id: string; lead: Lead; days: number }
  | { kind: "findings"; id: string; title: string; pending: number }
  | { kind: "undecided"; id: string; topic: Topic };

const dayOf = (t: number) => {
  const d = new Date(t);
  return Math.round(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / DAY);
};
export const daysBetween = (from: string, now: number) => dayOf(now) - dayOf(Date.parse(from));

type Book = {
  topics: Topic[];
  leads: Lead[];
  materials: Material[];
  sources: { id: string; kind: string; title: string; excerpt?: string }[];
  readings?: { source_id: string; pending: number }[];
};

export function meetings(book: Book): Meeting[] {
  const data = new Map(book.materials.map((m) => [m.source_id, m]));
  return book.sources
    .filter((s) => s.kind === "interview" && data.get(s.id)?.held_at)
    .map((s) => {
      const m = data.get(s.id)!;
      const questions = m.questions.filter((x) => !x.done).length;
      return { id: s.id, title: s.title, people: m.people, heldAt: m.held_at!, questions };
    })
    .sort((a, b) => a.heldAt.localeCompare(b.heldAt));
}

/** Che cosa fare adesso: incontri vicini, incontri passati senza note, risposte in ritardo, scelte ferme. */
export function todayItems(book: Book, now: number): TodayItem[] {
  const out: TodayItem[] = [];
  const written = new Set(book.sources.filter((s) => s.excerpt).map((s) => s.id));
  for (const m of book.materials) if (m.meeting_id) written.add(m.meeting_id);
  for (const meeting of meetings(book)) {
    const days = -daysBetween(meeting.heldAt, now);
    const past = Date.parse(meeting.heldAt) < now;
    if (days === 0 && !(past && written.has(meeting.id)))
      out.push({ kind: "meeting", id: meeting.id, meeting, when: "today" });
    else if (days === 1) out.push({ kind: "meeting", id: meeting.id, meeting, when: "tomorrow" });
    else if (days < 0 && days >= -14 && !written.has(meeting.id)) out.push({ kind: "notes", id: meeting.id, meeting });
  }
  for (const r of book.readings ?? []) {
    const source = book.sources.find((s) => s.id === r.source_id);
    if (source && r.pending) out.push({ kind: "findings", id: source.id, title: source.title, pending: r.pending });
  }
  for (const lead of book.leads) {
    if (lead.state !== "waiting" || !lead.waiting_since) continue;
    const days = daysBetween(lead.waiting_since, now);
    if (days >= WAIT_DAYS) out.push({ kind: "waiting", id: lead.id, lead, days });
  }
  for (const topic of book.topics)
    if (topic.state === "undecided") out.push({ kind: "undecided", id: topic.id, topic });
  return out;
}

const topicRank: Record<TopicState, number> = { undecided: 0, open: 1, clear: 2 };
/** Prima ciò che è fermo, poi ciò che si sta capendo, in fondo ciò che è chiaro. */
export const byState = (topics: Topic[]) =>
  [...topics].sort((a, b) => topicRank[a.state] - topicRank[b.state] || a.position - b.position);

const leadRank: Record<LeadState, number> = { todo: 0, waiting: 0, unconfirmed: 1, done: 2, dead: 3 };
/** Le piste figlie di `parent` ("" per le prime), da fare in cima e vicoli ciechi in fondo. */
export function childLeads(leads: Lead[], parent: string): Lead[] {
  const known = new Set(leads.map((l) => l.id));
  return leads
    .filter((l) => (known.has(l.parent_id) ? l.parent_id : "") === parent)
    .sort((a, b) => leadRank[a.state] - leadRank[b.state]);
}
export type Row = { topic: Topic; needs: Need[]; first: number };
/** Le parti del documento, nell'ordine dato alle cose da capire, con la numerazione continua di ciò che serve. */
export function documentRows(topics: Topic[], needs: Need[]): Row[] {
  let next = 1;
  return [...topics]
    .sort((a, b) => a.position - b.position)
    .map((topic) => {
      const mine = needs.filter((n) => n.topic_id === topic.id);
      const first = next;
      next += mine.length;
      return { topic, needs: mine, first };
    });
}
/** La bozza di una richiesta dalle cose scelte: prima il problema, poi quello che si è capito sugli argomenti toccati. */
export function draftFrom(topics: Topic[], chosen: Need[], goal: string) {
  const about = topics.filter((x) => chosen.some((n) => n.topic_id === x.id));
  const title = chosen.length === 1 ? chosen[0].text : about[0].title;
  const known = about.map((x) => x.known).filter(Boolean);
  return {
    title: title.length > 160 ? title.slice(0, 159).trimEnd() + "…" : title,
    body: [goal.trim(), ...known].filter(Boolean).join("\n\n").slice(0, 8000),
    requirements: chosen.map((n) => n.text),
    needs: chosen.map((n) => n.id),
    evidence: [...new Set(about.flatMap((x) => x.cites))].slice(0, 80),
  };
}
export const isOpenLead = (l: Lead) => l.state !== "done" && l.state !== "dead";

/** Il titolo di una nota è la sua prima riga. */
export function noteTitle(text: string): string {
  const first = text.trim().split("\n")[0].trim();
  return first.length > 90 ? first.slice(0, 89).trimEnd() + "…" : first;
}
/** Il testo senza i segni della formattazione Markdown, che in un elenco sono solo rumore. */
export const plain = (text: string) =>
  text
    .replace(/^\s*(#{1,6}|>|[-*+])\s+/gm, "")
    .replace(/\*\*|__|`/g, "")
    .replace(/\s+/g, " ")
    .trim();

/** L'inizio del testo dopo il titolo, per non ripetere la prima riga negli elenchi. */
export function noteRest(excerpt: string, title: string): string {
  const [first, ...others] = excerpt.trim().split("\n");
  const titled = first.trim() === title || (title.endsWith("…") && first.trim().startsWith(title.slice(0, -1)));
  const rest = plain(titled ? others.join("\n") : excerpt);
  if (rest.length <= 160) return rest;
  const cut = rest.slice(0, 160);
  return cut.slice(0, cut.lastIndexOf(" ") > 0 ? cut.lastIndexOf(" ") : 159) + "…";
}

/** I nomi delle fonti, con un numero in ordine di arrivo quando più fonti si chiamano allo stesso modo. */
export function numbered(
  sources: { id: string; at: string; name: string }[],
  label: (name: string, number: number) => string,
) {
  const out = new Map<string, string>();
  const seen = new Map<string, number>();
  for (const s of [...sources].sort((a, b) => a.at.localeCompare(b.at) || a.id.localeCompare(b.id))) {
    const number = (seen.get(s.name) ?? 0) + 1;
    seen.set(s.name, number);
    out.set(s.id, sources.some((o) => o.id !== s.id && o.name === s.name) ? label(s.name, number) : s.name);
  }
  return out;
}
