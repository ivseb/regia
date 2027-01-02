import type { CampaignApprovalChoices, CampaignApprovalInput, CampaignDecider } from "../../api/campagnaApi";

/** Ciò che la persona ha cambiato; il resto viene dalle scelte proposte. */
export type ApprovalDraft = Partial<CampaignApprovalInput>;

/** La scelta com'è adesso: si parte dall'organo del fondo (o dal primo che c'è) e dalla fase che chiede un'approvazione. */
export function approvalChoice(draft: ApprovalDraft, choices: CampaignApprovalChoices): CampaignApprovalInput {
  const decider: CampaignDecider = draft.decider ?? (choices.bodies.length > 0 || !choices.free ? "body" : "self");
  const proposed = decider === "body" ? choices.body || choices.bodies[0]?.id || "" : "";
  return { decider, id: decider === "self" ? "" : (draft.id ?? proposed), move_to: draft.move_to ?? choices.move_to };
}

/** Si può mandare: c'è chi decide. */
export const approvalReady = (c: CampaignApprovalInput): boolean => c.decider === "self" || c.id !== "";
