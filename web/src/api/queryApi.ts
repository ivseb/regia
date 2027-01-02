import { q, ApiError, call } from "../http";

// Linguaggio di query: autocompletamento e campi

export type QueryErrorInfo = { message: string; pos: number; end: number };
export type Suggestion = {
  kind: "field" | "value" | "keyword" | "operator" | "sort" | "direction";
  label: string;
  insert: string;
  detail?: string;
};
export type Suggestions = {
  from: number;
  to: number;
  context: "field" | "value" | "sort" | "direction";
  field?: string;
  items: Suggestion[];
  error?: QueryErrorInfo;
};
export type QueryField = {
  key: string;
  name: string;
  /** Tutti i nomi che portano al campo, in minuscolo. */
  names: string[];
  label: string;
  kind: string;
  source: "system" | "module" | "custom";
  data_type?: string;
  /** «ordina per» accetta il campo: solo queste intestazioni si possono premere. */
  sortable: boolean;
  /** Il verso quando la query non lo dice. */
  sort_asc?: boolean;
  /** Il valore può mancare: ha senso cercare «vuoto» e «presente». */
  nullable?: boolean;
  multi?: boolean;
  options?: { id: string; name: string; color?: string }[];
  /** Tipi a cui il campo si applica (assente = tutti). */
  types?: string[];
};

export const queryApi = {
  suggest: (query: string, pos: number, signal?: AbortSignal) =>
    fetch(`/api/v1/query/suggest?q=${q(query)}&pos=${pos}`, { credentials: "same-origin", signal }).then(
      async (res) => {
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new ApiError(res.status, data.code ?? "unknown", data.detail ?? res.statusText);
        const out = data as Suggestions;
        return { ...out, items: out.items ?? [] }; // un server vecchio può mandare null
      },
    ),
  fields: () => call<{ items: QueryField[] }>("GET", "/query/fields"),
};
