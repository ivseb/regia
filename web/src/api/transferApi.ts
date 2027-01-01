import { call } from "../http";
import type { DecisionRoute } from "./projectsApi";

export const previewTransfer = (input: { from_line_id: string; amount_cents: number }) =>
  call<DecisionRoute | null>("POST", "/finance/transfers/preview", input);
