import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { campagnaApi, type CampaignApprovalChoices, type CampaignDecider } from "../../api/campagnaApi";
import { EntitySelect, OptionSelect } from "../../components/select";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { approvalChoice, type ApprovalDraft } from "./approval-model";

const DECIDERS: CampaignDecider[] = ["body", "group", "member", "self"];

/** Chi può decidere la campagna e dove passerebbero le richieste. */
export const useApprovalChoices = (campaign: string, enabled = true) =>
  useQuery({
    queryKey: ["campagne", campaign, "approval"],
    queryFn: () => campagnaApi.approvalChoices(campaign),
    enabled,
  });

/** Chi firma per tutte e in quale fase passano le richieste approvate. */
export function ApprovalFields({
  choices,
  draft,
  onChange,
}: {
  choices: CampaignApprovalChoices;
  draft: ApprovalDraft;
  onChange: (d: ApprovalDraft) => void;
}) {
  const t = useT();
  const stateName = useStateName();
  const type = useQuery({ queryKey: ["type", "business_request"], queryFn: () => api.type("business_request") });
  const now = approvalChoice(draft, choices);
  if (!choices.free && choices.bodies.length === 0)
    return <p className="m-0 text-[13.5px] text-flag">{t("campaign.approval.nobody")}</p>;
  const pick = (id: string) => onChange({ ...draft, decider: now.decider, id });
  return (
    <>
      <div className="flex flex-col gap-1">
        <span className="label text-muted" id="chi-firma">
          {t("campaign.approval.who")}
        </span>
        {choices.free && (
          <OptionSelect
            className="field"
            aria-label={t("campaign.approval.who")}
            value={now.decider}
            onChange={(v) => onChange({ move_to: draft.move_to, decider: v as CampaignDecider })}
            options={DECIDERS.filter((d) => d !== "body" || choices.bodies.length > 0).map((d) => ({
              value: d,
              label: t(`campaign.approval.decider.${d}`),
            }))}
          />
        )}
        {now.decider === "body" && (
          <OptionSelect
            className="field"
            aria-label={t("campaign.approval.decider.body")}
            value={now.id}
            onChange={pick}
            options={choices.bodies.map((b) => ({ value: b.id, label: b.name }))}
          />
        )}
        {(now.decider === "group" || now.decider === "member") && (
          <EntitySelect
            kind={now.decider}
            aria-label={t(`campaign.approval.decider.${now.decider}`)}
            value={now.id}
            onChange={pick}
          />
        )}
        {now.decider === "self" && <span className="text-[12px] text-muted">{t("campaign.approval.selfHelp")}</span>}
      </div>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("campaign.approval.moveTo")}</span>
        <OptionSelect
          className="field"
          value={now.move_to}
          onChange={(v) => onChange({ ...draft, move_to: v })}
          noneLabel={t("campaign.close.remain")}
          options={(type.data?.states ?? [])
            .filter((s) => s.category !== "done" && s.category !== "cancelled")
            .map((s) => ({ value: s.name, label: stateName(s.name, s.labels) }))}
        />
        <span className="text-[12px] text-muted">{t("campaign.approval.moveHelp")}</span>
      </label>
    </>
  );
}
