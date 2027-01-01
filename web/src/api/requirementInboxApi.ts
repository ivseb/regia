import { call } from "../http";

// Requisiti: celle da verificare per il numero nel menu; il resto
// dell'API dei requisiti è in requirementsApi.ts (caricato con le pagine).
export type VerifyItem = {
  requirement_id: string;
  requirement_key: string;
  title: string;
  category: string;
  scope: "project" | "application";
  impact_key: string;
  application: string;
  team: string;
  request_key: string;
  request_title: string;
  implemented_by: string | null;
  since: string;
};
export const requirementInbox = (limit?: number) =>
  call<{ items: VerifyItem[]; more: boolean }>("GET", `/requirements/inbox${limit ? `?limit=${limit}` : ""}`);
