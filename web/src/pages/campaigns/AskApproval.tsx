import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ApprovalFields, useApprovalChoices } from "./ApprovalFields";
import { approvalChoice, approvalReady, type ApprovalDraft } from "./approval-model";
import { CampaignDialog } from "./campaign-ui";

/** Chiede una sola approvazione per tutte le richieste dentro una campagna già chiusa. */
export function AskApproval({ c, onDone }: { c: CampagnaPagina; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const choices = useApprovalChoices(c.id);
  const [draft, setDraft] = useState<ApprovalDraft>({});
  const now = choices.data && approvalChoice(draft, choices.data);
  const ask = useSingleSubmission({
    mutationFn: () => campagnaApi.askApproval(c.id, now!),
    onSuccess: async () => {
      for (const k of ["campagne", "finance", "todo"]) await qc.invalidateQueries({ queryKey: [k] });
      onDone();
    },
  });
  return (
    <CampaignDialog title={t("campaign.approval.title")} testid="approva-dialogo">
      <p className="m-0 text-[13.5px]">{t("campaign.approval.text")}</p>
      {choices.isLoading && <Loading />}
      {choices.data && <ApprovalFields choices={choices.data} draft={draft} onChange={setDraft} />}
      <ErrorNote error={choices.error ?? ask.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={ask.isPending || !now || !approvalReady(now)}
          onClick={() => ask.mutate()}
        >
          {t(now?.decider === "self" ? "campaign.approval.decideNow" : "campaign.approval.send")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </CampaignDialog>
  );
}
