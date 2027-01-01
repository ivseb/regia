export type ImportMapping = {
  columns: Record<string, string>;
  delimiter?: string;
  date_format?: string;
  decimal?: string;
  defaults?: Record<string, string>;
};
export type ImportTarget = "cost_entries" | "work_logs";
export type ImportProfile = { id: string; name: string; target: string; mapping: ImportMapping; updated_at: string };
export type ImportRowError = { row: number; field?: string; message: string };
export type ImportPreviewRow = {
  row: number;
  element_key: string;
  entry_date: string;
  amount_cents: number;
  currency: string;
  amount_base_cents: number;
  category: string;
  kind: string;
  description: string;
  source_ref: string;
  duplicate: boolean;
  /** Il numero dell'ordine che la riga scala. */
  order_ref?: string;
  // Solo per le ore (target work_logs).
  person?: string;
  minutes?: number;
  activity_type?: string;
};
export type ImportRun = {
  id: string;
  target: ImportTarget;
  profile_id: string | null;
  profile: string | null;
  file_name: string;
  status: "preview" | "done" | "rolled_back" | "failed";
  rows_total: number;
  rows_ok: number;
  rows_error: number;
  rows_duplicate: number;
  errors: ImportRowError[];
  preview: ImportPreviewRow[];
  dry_run: boolean;
  created_by: string | null;
  created_at: string;
  finished_at: string | null;
  /** Che cosa toglie annullarla: solo nell'elenco, per chi può farlo. */
  undo?: {
    rows: number;
    amount_cents: number;
    first_day: string;
    last_day: string;
    closed_periods: string[];
    blocked: boolean;
  };
};
/** Che cosa cambia ricalcolando il costo delle ore, o eliminando una tariffa. */
export type RecostPreview = {
  changed_hours: number;
  uncosted_hours: number;
  before_cents: number;
  after_cents: number;
  closed_periods: string[];
};
