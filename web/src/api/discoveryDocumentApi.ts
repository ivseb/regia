import { call, q } from "../http";

/** Una parte del documento. `by` c'è solo se l'ha scritta una persona; `newer` è come l'AI la scriverebbe adesso. */
export type DocumentPart = {
  key: string;
  /** Solo nelle parti aggiunte da una persona: le altre hanno il nome della loro chiave. */
  title?: string;
  text: string;
  cites: string[];
  by?: string;
  at?: string;
  newer?: string;
};
export type DocumentEffect = "new" | "change" | "same" | "unsure";
export type DocumentApp = {
  piece: string;
  /** Vuoto se in Architettura non c'è. */
  id?: string;
  name: string;
  effect: DocumentEffect;
  note: string;
  said?: string;
  /** Vero se «said» l'ha riscritto una persona. */
  own?: boolean;
  differs?: string;
  cites: string[];
  by?: string;
};
export type DocumentState = {
  /** Vuoto se nessuno l'ha ancora chiesto. */
  state: "" | "asked" | "running" | "done" | "failed";
  error?: string;
  built: string | null;
  rev: number;
  /** Dopo è stato riscritto il quadro da cui nasce. */
  stale: boolean;
};
export type RequestDocument = DocumentState & {
  parts: DocumentPart[];
  apps: DocumentApp[];
  name: string;
  sources: number;
  /** Poggiava su una fonte che non è più comune. */
  gone: boolean;
  removed: { piece: string; name: string; by: string }[];
};
/** Ciò che Architettura sa di un'applicazione, per chi guarda. */
export type CensusApp = {
  id: string;
  key: string;
  name: string;
  code: boolean;
  summary?: string;
  criticality?: string;
  data?: string;
  team?: string;
  exposure?: string;
  links: { source: string; name: string; target: string; protocol?: string; data?: string }[];
  verdict?: "change" | "same" | "ask";
  code_note?: string;
};
export type DocumentView = { document: RequestDocument; census: Record<string, CensusApp> };

export const discoveryDocumentApi = {
  get: (id: string, signal?: AbortSignal) =>
    call<DocumentView>("GET", "/discovery/" + q(id) + "/document", undefined, undefined, signal),
};
