// «Progetto» in sola lettura e indice dei contenuti della Configurazione (internal/api/config_progetto.go):
// un solo quadro di come funziona il progetto in questa organizzazione, e l'elenco leggero di ciò che si può
// cercare dentro le pagine di configurazione (regole, fasi, campi, organi…).
import { call } from "./api";
import type { PolicyDetail } from "./chiApprovaApi";
import type { PlanRow, PlanTemplate } from "./pianodocApi";
import type { ReportSettings } from "./reportApi";

export type ProgettoReview = {
  key: string;
  name: string;
  scope: "project" | "work_package";
  mandatory: boolean;
  team: string;
  template: string;
  can_edit: boolean;
};
export type ProgettoBody = {
  id: string;
  name: string;
  kind_name: string;
  where: ("gate" | "change_request")[];
  by_kind: boolean;
  bookable: boolean;
  from_model: string;
};

export type ProgettoView = {
  default_template: string;
  auto_from_request: boolean;
  tolerance_days: number;
  tolerance_budget_pct: number;
  templates: PlanTemplate[];
  roles: { key: string; name: string }[];
  gate: PolicyDetail[];
  documents: { rows: PlanRow[]; gate_mode: "block" | "warn" | ""; from_model: string };
  reviews: ProgettoReview[];
  reviews_from_model: string;
  bodies: ProgettoBody[];
  report: ReportSettings;
  models: string[];
};

export type ContenutoKind = "policy" | "phase" | "field" | "body" | "review" | "document" | "gate";

export type Contenuto = {
  kind: ContenutoKind;
  id: string;
  name: string;
  context: string;
  area?: string;
  hash?: string;
  can_edit: boolean;
  owners: string[];
};

export const configProgettoApi = {
  progetto: () => call<ProgettoView>("GET", "/configurazione/progetto"),
  contenuti: () => call<{ items: Contenuto[] }>("GET", "/configurazione/contenuti"),
};
