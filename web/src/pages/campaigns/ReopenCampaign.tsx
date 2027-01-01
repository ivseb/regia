import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { CampaignDialog } from "./campaign-ui";

/** Riapre una campagna chiusa per sbaglio o troppo presto, con il perché. */
export function ReopenCampaign({ c, onDone }: { c: CampagnaPagina; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [reason, setReason] = useState("");
  const reopen = useSingleSubmission({
    mutationFn: () => campagnaApi.reopen(c.id, reason),
    onSuccess: async () => {
      for (const k of ["campagne", "finance"]) await qc.invalidateQueries({ queryKey: [k] });
      onDone();
    },
  });
  return (
    <CampaignDialog title={t("campaign.reopen.title")} testid="riapri-dialogo">
      <p className="m-0 text-[13px] text-muted">{t("campaign.reopen.text")}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("campaign.reopen.why")}</span>
        <textarea
          className="field"
          rows={2}
          maxLength={2000}
          required
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <ErrorNote error={reopen.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={reopen.isPending || !reason.trim()}
          onClick={() => reopen.mutate()}
        >
          {t("campaign.reopen.confirm")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </CampaignDialog>
  );
}
