// Pianificazione (Gantt, roadmap, carico dei team).
export type PlanTask = {
  id: string;
  key: string;
  application: string;
  team_id: string | null;
  team: string | null;
  state: string;
  state_category: string;
  start: string | null;
  end: string | null;
  estimate_effort_days: number | null;
  depends_on: string[];
  team_capacity: number;
};
export type RequestWindow = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  start: string | null;
  end: string | null;
  desired_date: string | null;
  regulatory_deadline: string | null;
  is_mandatory: boolean;
  driver: string | null;
  impacts: number;
  scheduled: number;
  phase_index: number;
  phase_count: number;
  /** La richiesta è confluita in un progetto (progetti, passo 6). */
  in_project?: boolean;
};
export type Plan = { request: RequestWindow; tasks: PlanTask[]; can_edit: boolean };
export type PlanChange = { id: string; key: string; start: string; end: string; cause: string };
export type TeamLoad = {
  id: string;
  name: string;
  capacity_days_week: number;
  weeks: { week: string; load_days: number; capacity_days: number }[];
};

export type ImpactInput = {
  application_id?: string;
  team_id?: string;
  change_kind?: string;
  technical_note?: string;
  estimate_effort_days?: number;
  depends_on?: string[];
  /** Le stime da svuotare, per nome: un numero che manca dalla modifica resta com'è. */
  clear?: ("estimate_effort_days" | "estimate_cost_cents")[];
};
