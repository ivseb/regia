// Story e difetti delle applicazioni affidate, nel portale del fornitore (internal/api/suppliers/supplier_work.go).
import { call, q } from "./";

export type SupplierWorkRow = {
  id: string;
  key: string;
  type: string;
  type_name: string;
  title: string;
  state: string;
  state_category: string;
  assignee: string | null;
  application_key: string;
  application_title: string;
  updated_at: string;
};

export type SupplierWorkTransition = { to: string; label: string; comment_required: boolean };

export type SupplierWorkItem = {
  id: string;
  key: string;
  type: string;
  type_name: string;
  title: string;
  body_text: string;
  state: string;
  state_category: string;
  version: number;
  assignee: string | null;
  application_key: string;
  application_title: string;
  transitions: SupplierWorkTransition[];
};

const base = "/supplier-portal/work";

export const supplierWorkApi = {
  list: () => call<{ items: SupplierWorkRow[] }>("GET", base),
  get: (key: string) => call<SupplierWorkItem>("GET", `${base}/${q(key)}`),
  update: (key: string, b: { version: number; title: string; body_text: string }) =>
    call<SupplierWorkItem>("PATCH", `${base}/${q(key)}`, b),
  transition: (key: string, b: { to: string; comment: string }) =>
    call<SupplierWorkItem>("POST", `${base}/${q(key)}/transition`, b),
  createDefect: (b: { application: string; title: string; body_text: string }) =>
    call<SupplierWorkItem>("POST", base, b),
};
