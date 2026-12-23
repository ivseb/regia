// Ciò che è stato chiesto sulle applicazioni e com'è andata (internal/api/devsecops/devsecops_posture.go, actions): le
// richieste della sicurezza, i rischi da accettare, i problemi dichiarati non contare e ciò che si è fatto partire.
import { call, q } from "./";
import { queryString } from "../http";
import type { App, Ask, Closure, Waiver } from "./postureApi";
import type { Fix } from "./reachApi";
import type { OpKind, OpStatus } from "../pages/vulnerabilities/vulnOps";

export type ActionState = "sent" | "taken" | "back" | "time" | "answered" | "done" | "unconfirmed" | "closed";
export type Action = Ask & {
  application: App;
  state: ActionState;
  waits: "" | "security" | "owner" | "check";
  /** Il prossimo passo tocca a chi guarda; l'ha chiesta chi guarda; chi guarda risponde dell'applicazione. */
  yours: boolean;
  by_you: boolean;
  owns: boolean;
  late: boolean;
  /** La versione o il rischio di cui si parla. */
  about: string;
  fixes: Fix[];
  total: number;
  left: number;
  where: string[];
};
/** Un rischio accettato o rifiutato di recente. */
export type DecidedRisk = {
  id: string;
  key: string;
  application: App;
  accepted: boolean;
  until: string;
  packages: string[];
  requested_by: string;
  by_you: boolean;
  requested_at: string;
  decided_at: string | null;
};
export type Run = {
  id: string;
  kind: OpKind;
  application: App;
  service: string;
  package: string;
  environment: string;
  status: OpStatus;
  reason: string;
  url: string;
  requested_by: string;
  by_you: boolean;
  at: string;
  finished_at: string | null;
};
export type Actions = {
  at: string;
  asks: Action[];
  waivers: Waiver[];
  closures: Closure[];
  decided: DecidedRisk[];
  runs: Run[];
  secures: boolean;
};
export type Step = "take" | "done" | "time" | "grant" | "refuse" | "seen" | "withdraw";
export type SetAside = {
  application: string;
  package: string;
  problem: string;
  choice: "accept" | "not_ours";
  reason: string;
  justification?: string;
  until: string;
};

export const actionsApi = {
  list: (f: { application?: string; mine?: boolean } = {}) =>
    call<Actions>(
      "GET",
      `/devsecops/actions${queryString({ application: f.application, mine: f.mine ? "1" : undefined })}`,
    ),
  step: (id: string, step: Step, note = "", until = "") =>
    call<unknown>("POST", `/devsecops/actions/${q(id)}/steps`, { step, note, until }),
  setAside: (b: SetAside) => call<{ problems: number; pending: boolean }>("POST", "/devsecops/actions/decisions", b),
};
