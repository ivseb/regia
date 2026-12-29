import { call, q } from "../http";
import type { LeadKind } from "./discoveryNotebookApi";

type WorkState = "asked" | "running" | "done" | "failed";
/** A che punto è la lettura di una fonte e quante proposte aspettano una persona. */
export type Reading = {
  source_id: string;
  version: number;
  state: WorkState;
  error?: string;
  pending: number;
  total: number;
};
export type SuggestionKind = "fact" | "opinion" | "idea" | "lead" | "question";
export type Suggestion = {
  id: string;
  source_id: string;
  version: number;
  kind: SuggestionKind;
  lead_kind: "" | LeadKind;
  topic_id: string;
  /** Il titolo proposto quando nessuna cosa da capire c'entra. */
  new_topic: string;
  text: string;
  why: string;
  quote: string;
  moment: string;
  state: "new" | "accepted" | "discarded";
  lead_id: string;
  rev: number;
  /** Chi ha deciso. */
  name: string;
};
export type Verdict = {
  id: string;
  rev: number;
  state: Suggestion["state"];
  text?: string;
  topic_id?: string;
  new_topic?: string;
};
/** L'uso dell'AI in una Discovery: spesa e tetto del mese, in dollari. */
export type AssistantState = { reading: boolean; reader: string; spent: number; limit: number; can_read: boolean };
export type Proof = { repo: string; file: string; line: number; shows: string; url: string };
/** Una domanda al codice del prodotto. La risposta, quando c'è, è una fonte comune. */
/** Un'applicazione sulla strada di un cambiamento; senza `verdict` non è ancora stata guardata. */
export type ReachApp = {
  id: string;
  name: string;
  team?: string;
  level: number;
  /** Da quale applicazione ci si arriva. */
  from?: string;
  code?: boolean;
  verdict?: "change" | "same" | "ask" | "unread";
  note?: string;
  answer?: string;
  evidence?: Proof[];
};
/** Un collegamento visto nel codice e assente in Architettura; `target` manca se il nome non è nel catalogo. */
export type ReachLink = { app: string; with: string; how: string; target?: string; added?: boolean };
export type Reach = {
  apps: ReachApp[];
  links: ReachLink[];
  decide: string[];
  hidden?: number;
  more?: boolean;
  skipped?: number;
};
export type Lookup = {
  id: string;
  /** Una cosa sola da cercare nel codice, oppure dove tocca un lavoro. */
  kind: "question" | "reach";
  start: string[];
  question: string;
  topic_id: string;
  repository: string;
  production: boolean;
  state: WorkState;
  looking?: string;
  error?: string;
  targets: { name: string; commit: string; partial?: boolean }[];
  outcome: "" | "yes" | "partial" | "no" | "reach";
  result: { answer: string; evidence: Proof[]; unsure: string[]; reach?: Reach };
  source_id: string;
  cost: number;
  name: string;
  asked: string;
  finished: string | null;
};
export type Chat = { id: string; title: string; own_notes: boolean; company: boolean; at: string };
export type ChatCite = {
  number: number;
  source_id?: string;
  version?: number;
  label: string;
  kind: string;
  ref?: string;
  quote?: string;
};
export type ChatAnswer = {
  text: string;
  found: boolean;
  cites: ChatCite[];
  read: { source_id?: string; label: string; whole: boolean }[];
  skipped: number;
  next: string[];
  cost: number;
  /** Le voci di cui si parla e le modifiche che la persona può confermare. */
  about?: { id: string; text: string }[];
  draft?: TalkChange[];
  /** La bozza non aspetta più; `saved` è ciò che la persona ha confermato. */
  closed?: boolean;
  saved?: TalkChange[];
  reply?: boolean;
  /** La voce a cui la persona stava rispondendo. */
  on?: string;
  /** Assente quando la risposta c'è; `error` è il codice del motivo per cui non c'è. */
  state?: "running" | "failed";
  error?: string;
};
/** Una modifica a cui si arriva parlando: vale solo quando una persona la conferma. */
export type TalkChange = {
  do: "decide" | "answer" | "confirm" | "reject" | "correct" | "ask" | "note";
  /** La voce del quadro o la decisione che cambia. */
  on?: string;
  /** La voce com'era, o la domanda di una decisione nuova. */
  title?: string;
  text?: string;
  who?: string;
  /** La scelta di prima, se se ne cambia una. */
  was?: string;
};
export type Exchange = { seq: number; question: string; answer: ChatAnswer; at: string };
/** Una domanda appena affidata all'assistente: la risposta arriva dopo, nella conversazione. */
export type Asked = { chat: Chat; exchange: Exchange };
/** L'ultima cosa che la persona ha scritto per rispondere a una voce, e che cosa ne è uscito. */
export type Reply = { item: string; chat: string; exchange: Exchange };
export type Tidy = {
  known: string;
  conflicts: { question: string; sides: { text: string; who: string; cites: string[] }[] }[];
  missing: string[];
  rev: number;
};
export type PictureCite = { source_id: string; version: number; quote: string; moment?: string };
export type PicturePart = { text: string; who?: string; cites: PictureCite[] };
export type PictureKind = "known" | "conflict" | "insight" | "gap";
/** Una voce del quadro; `mark` è ciò che ha deciso una persona. */
export type PictureItem = {
  id: string;
  kind: PictureKind;
  area: string;
  text: string;
  why?: string;
  wrong_if?: string;
  ask?: string;
  who?: string;
  cites: PictureCite[];
  parts: PicturePart[];
  /** Chi ha scritto la domanda, se non viene dall'AI. */
  by?: string;
  answer?: string;
  /** Chi ha dato la risposta, se non è chi l'ha scritta. */
  said?: string;
  /** Non c'era nel quadro di prima. */
  new?: boolean;
  /** Come l'AI direbbe adesso una deduzione confermata, da quando ci sono testi che chi l'ha confermata non aveva. */
  newer?: { text: string; why?: string };
  mark?: "kept" | "fixed" | "asked" | "done" | "dropped";
  marked_by?: string;
  marked_at?: string;
};
export type Picture = {
  /** Vuoto se nessuno l'ha ancora chiesto. */
  state: "" | WorkState;
  error?: string;
  built: string | null;
  read: number;
  /** Quante fonti comuni sono arrivate o cambiate dopo. */
  news: number;
  rev: number;
  /** Le tre righe in cima; un quadro scritto prima che esistessero ha solo il riassunto. */
  problem?: string;
  asked?: string;
  blocks?: string;
  brief?: string;
  changes: string[];
  items: PictureItem[];
  skipped: string[];
  name: string;
  /** Poggiava su una fonte che non è più comune: il riassunto non si mostra finché non si riscrive. */
  gone: boolean;
};
export type PictureChoice = { items: string[]; mark?: string; text?: string; who?: string; side?: number };
export type Prepared = { questions: { text: string; why: string }[] };

const base = (id: string) => "/discovery/" + q(id);
const get = <T>(path: string, signal?: AbortSignal) => call<T>("GET", path, undefined, undefined, signal);

export const discoveryAssistantApi = {
  suggestions: (id: string, source: string, signal?: AbortSignal) =>
    get<{ items: Suggestion[] }>(base(id) + "/suggestions?source=" + q(source), signal),
  chats: (id: string, signal?: AbortSignal) => get<{ items: Chat[] }>(base(id) + "/chats", signal),
  chat: (id: string, chat: string, signal?: AbortSignal) =>
    get<{ chat: Chat; exchanges: Exchange[] }>(base(id) + "/chats/" + q(chat), signal),
  deleteChat: (id: string, chat: string) => call<void>("DELETE", base(id) + "/chats/" + q(chat)),
};
