import { useQueryClient } from "@tanstack/react-query";

// La scheda e le anteprime condividono le sezioni e le stesse regole di aggiornamento.
export { DemandData as DemandFacts } from "../demand/DemandData";
export { Approvals, awaitsMyDecision } from "./ElementApprovals";
export { History, fieldNamesOf } from "./ElementHistory";
export { People } from "./ElementPeople";
export { Transitions } from "./TransitionActions";
export { describe } from "./describeActivity";
export { decisionName, roleName } from "./historyText";

/** Aggiorna le viste che dipendono dall'elemento (dopo un passaggio, una decisione, una modifica). */
export function useRefreshElement(refKey: string) {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["element", refKey] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["inbox"] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    qc.invalidateQueries({ queryKey: ["links", refKey] });
    // Nome, descrizione e fase di applicazioni e asset si leggono anche sulla mappa e negli elenchi di Architettura.
    qc.invalidateQueries({ queryKey: ["ea"] });
    qc.invalidateQueries({ queryKey: ["assets"] });
  };
}
