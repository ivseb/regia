import { call, q } from "../http";

export type Passage = { id: number; text: string };
export const kinds = ["br", "analysis", "minutes", "test", "other"] as const;
export type Row = { ref: number; text: string; test?: string; application?: string; create?: boolean; key?: string };
export type ProjectDoc = {
  verifier?: string;
  title: string;
  summary: string;
  kind: (typeof kinds)[number];
  phase: string;
  origin: string;
  sources: Passage[];
  requirements: Row[];
  systems: Row[];
  questions: Row[];
};
export type Version = { revision: number; when: string; who: string; document: ProjectDoc };

export type Outcome = {
  status: "duplicate" | "restricted" | "ambiguous" | "new" | "review" | "simulated" | "saved";
  key?: string;
  title?: string;
  revision: number;
  can_update: boolean;
  match?: "origin" | "title" | "similar" | "exact" | "extract";
  previous?: ProjectDoc;
};

type BriefInput = {
  tenant?: string;
  unit_id?: string;
  mode: "save" | "simulate" | "check";
  document: ProjectDoc;
  request_id?: string;
  fingerprint?: string;
  target?: string;
  revision?: number;
};
export const projectBriefApi = {
  history: (ref: string) => call<{ items: Version[] | null; edit: boolean }>("GET", `/projects/${q(ref)}/briefs`),
  submit: (input: BriefInput) => call<Outcome>("POST", "/projects/brief", input),
};
