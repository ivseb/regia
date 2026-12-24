// Importare i fogli Excel dei risultati di Checkmarx (internal/modules/devsecops/pipeline/results_import.go).
import { call } from "../http";

export type ResultCount = {
  kind: "sca" | "containers" | "config" | "secrets" | "code";
  total: number;
  critical: number;
  high: number;
};

export type ResultPart = {
  project: string;
  branch: string;
  scanned_at: string;
  counts: ResultCount[];
  service: string;
  known: boolean;
  application_id: string;
  application: string;
  version: string;
  latest: boolean;
};

export type ResultsPreview = {
  parts: ResultPart[];
  problems: { sheet: string; code: "unknown_sheet" | "skipped_rows"; rows: number }[];
  can_create: boolean;
};

export type ResultsChoice = { project: string; branch: string; service: string; application: string };

function form(files: File[], choices?: ResultsChoice[]): FormData {
  const f = new FormData();
  if (choices) f.append("choices", JSON.stringify(choices));
  for (const x of files) f.append("file", x);
  return f;
}

export const resultsImportApi = {
  preview: (files: File[]) => call<ResultsPreview>("POST", "/devsecops/vuln/results/preview", form(files)),
  save: (files: File[], choices: ResultsChoice[]) =>
    call<{ parts: number; problems: number; unchanged: number }>(
      "POST",
      "/devsecops/vuln/results",
      form(files, choices),
    ),
};
