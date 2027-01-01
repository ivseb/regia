// Procedura guidata «Coinvolgi un team»: anteprima e conferma (internal/api/demand/involve_team.go).
import { call } from "./";

export type InvolveInput = {
  team_id?: string;
  new_team?: string;
  process: string;
  /** Fase d'ingresso; vuoto = quando la richiesta si crea. */
  phase: string;
  when: string;
  review: boolean;
  work: boolean;
  mandatory: boolean;
};

export type InvolveResult = {
  team: string;
  team_new: boolean;
  review: {
    type_key: string;
    type_name: string;
    template_key: string;
    mandatory: boolean;
    no_members: boolean;
  } | null;
  work: boolean;
  rule: { key: string; name: string; process: string; process_name: string; on: string; phase: string; when: string };
  version: number;
  warnings: string[];
  applied: boolean;
};

export const involveApi = {
  preview: (i: InvolveInput) => call<InvolveResult>("POST", "/involve/preview", i),
  apply: (i: InvolveInput) => call<InvolveResult>("POST", "/involve", i),
};
