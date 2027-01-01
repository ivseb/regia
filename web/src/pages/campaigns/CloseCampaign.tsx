import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { OptionSelect } from "../../components/select";
import { ErrorNote, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { ClosingGaps } from "./ClosingGaps";
import { CampaignDialog } from "./campaign-ui";

/** Chiude la campagna: prima dice che cosa è rimasto a metà, poi che cosa succede; alla fine chi non si è potuto spostare. */
export function CloseCampaign({ c, onDone }: { c: CampagnaPagina; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const stateName = useStateName();
  const type = useQuery({ queryKey: ["type", "business_request"], queryFn: () => api.type("business_request") });
  const [note, setNote] = useState("");
  const [move, setMove] = useState("");
  const close = useSingleSubmission({
    mutationFn: () => campagnaApi.close(c.id, { note, move_over_to: move || undefined }),
    onSuccess: async (res) => {
      await qc.invalidateQueries({ queryKey: ["campagne"] });
      if (res.skipped.length === 0) onDone();
    },
  });
  const early = !!c.closes_from;
  if (close.data)
    return (
      <CampaignDialog title={t("campaign.close.done")} testid="chiudi-dialogo">
        <p className="m-0 text-[13.5px]">
          {t("campaign.close.skipped", { count: close.data.skipped.length, keys: close.data.skipped.join(", ") })}
        </p>
        <div>
          <button type="button" className="btn" onClick={onDone}>
            {t("common.close")}
          </button>
        </div>
      </CampaignDialog>
    );
  return (
    <CampaignDialog title={t("campaign.close.titolo")} testid="chiudi-dialogo">
      <ClosingGaps campaign={c.id} />
      <p className="m-0 text-[13px] text-muted">{t("campaign.close.testo")}</p>
      {early && (
        <p className="m-0 text-[13.5px] font-semibold text-flag">
          {t("campaign.close.early", { date: date(c.closes_from) })}
        </p>
      )}
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t(early ? "campaign.close.earlyWhy" : "campaign.close.nota")}</span>
        <textarea
          className="field"
          rows={2}
          maxLength={2000}
          required={early}
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("campaign.close.sposta")}</span>
        <OptionSelect
          className="field"
          value={move}
          onChange={setMove}
          noneLabel={t("campaign.close.remain")}
          options={(type.data?.states ?? [])
            .filter((s) => s.category !== "done")
            .map((s) => ({ value: s.name, label: stateName(s.name, s.labels) }))}
        />
        <span className="text-[12px] text-muted">{t("campaign.close.moveHelp", { year: c.fiscal_year })}</span>
      </label>
      <ErrorNote error={close.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={close.isPending || (early && !note.trim())}
          onClick={() => close.mutate()}
          data-testid="conferma-chiusura"
        >
          {t("campaign.close.conferma")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </CampaignDialog>
  );
}
