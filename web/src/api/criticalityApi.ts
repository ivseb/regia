import { call } from "../http";

/** Un’etichetta vuota mantiene il nome di sistema della criticità. */
export type CriticalityLabel = { value: string; label: string };
type Labels = { items: CriticalityLabel[] };

const path = "/architecture/criticality-labels";
export const criticalityApi = {
  labels: () => call<Labels>("GET", path),
  save: (items: CriticalityLabel[]) => call<Labels>("PUT", path, { items }),
};
