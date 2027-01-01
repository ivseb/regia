import type { DeliveryMode, PlanItemView } from "../../api/projectsApi";
import type { Run } from "./PhaseControls";

export const DELIVERY_MODES: readonly DeliveryMode[] = ["agile", "waterfall", "supplier"];

export type PlanItemEditor = { item: PlanItemView; busy: boolean; run: Run };
