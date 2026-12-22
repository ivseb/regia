// Il progetto nel dettaglio della richiesta del portale (internal/modules/report/portal/portal_project.go,
// internal/modules/projects/numbers/portal.go): ciò che la Panoramica del progetto già calcola, per chi segue la richiesta.
import type { RAG } from "../../api/reportApi";

export type PortalPlanPhase = {
  id: string;
  name: string;
  ordinal: number;
  gate_enabled: boolean;
  gate_status: string;
  progress: number;
};

export type PortalProject = {
  progress: {
    key: string;
    title: string;
    state: string;
    state_category: string;
    /** Le fasi del piano (vuoto se non ne ha) e se il piano ha già le sue parti. */
    phases: PortalPlanPhase[];
    planned: boolean;
    /** Avanzamento del progetto, 0..100. */
    progress: number;
    next_milestone?: { title: string; date: string | null };
    coordinators: { role: string; name: string }[];
  };
  /** L'ultimo status report pubblicato: periodo che chiude, semaforo e sintesi di chi coordina (markdown). */
  report?: { period_end: string; submitted_at: string | null; overall: RAG; summary?: string };
};
