import { call, q } from "../http";

/** I dati che si mandano (demand.Data); "" svuota driver e date, clear svuota le stime. */
export type DemandPatch = {
  requesting_unit_id?: string;
  driver?: string;
  is_mandatory?: boolean;
  regulatory_deadline?: string;
  desired_date?: string;
  estimate_low_cents?: number;
  estimate_high_cents?: number;
  estimate_effort_days?: number;
  /** Stima di massima nel tempo: i due trimestri insieme; "" su entrambi la toglie. */
  period_from?: string;
  period_to?: string;
  reason?: string;
  clear?: ("estimate_low_cents" | "estimate_high_cents" | "estimate_effort_days")[];
};

export const patchDemand = (id: string, d: DemandPatch) => call<void>("PATCH", `/demand/requests/${q(id)}`, d);
