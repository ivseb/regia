import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { OptionSelect } from "../../components/select";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type CampagnaPagina, type CampaignRules as Rules } from "../../api/campagnaApi";

const RULES: { key: "hold_submissions" | "hold_budgets"; label: Key; help: Key }[] = [
  { key: "hold_submissions", label: "campaign.rules.submissions", help: "campaign.rules.submissionsHelp" },
  { key: "hold_budgets", label: "campaign.rules.budgets", help: "campaign.rules.budgetsHelp" },
];

/** Le regole facoltative della campagna. Chi la legge soltanto vede solo quelle accese. */
export function CampaignRules({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const save = useSingleSubmission({
    mutationFn: (rule: Partial<Rules>) => campagnaApi.update(c.id, rule),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["campagne"] }),
  });
  const editable = c.can_manage && c.status !== "closed";
  const funds = useQuery({ queryKey: ["campagne", "funds"], queryFn: campagnaApi.funds, enabled: editable });
  const choices = funds.data?.items ?? [];
  const shown = editable ? RULES : RULES.filter((r) => c[r.key]);
  if (shown.length === 0 && !c.fund) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.rules.title")} data-testid="campaign-rules">
      <SectionTitle>{t("campaign.rules.title")}</SectionTitle>
      {editable && <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.rules.help")}</p>}
      {editable && choices.length > 0 ? (
        <label className="flex max-w-md flex-col gap-1">
          <span className="font-semibold">{t("campaign.rules.fund")}</span>
          <OptionSelect
            className="field"
            aria-label={t("campaign.rules.fund")}
            value={c.fund_id}
            noneLabel={t("campaign.rules.fundAll")}
            onChange={(fund_id) => save.mutate({ fund_id })}
            options={choices.map((f) => ({ value: f.id, label: f.name }))}
          />
          <span className="text-[13px] text-muted">{t("campaign.rules.fundHelp")}</span>
        </label>
      ) : (
        c.fund && <Rule label={t("campaign.rules.fundIs", { fund: c.fund })} help={t("campaign.rules.fundHelp")} />
      )}
      {shown.map((r) =>
        editable ? (
          <label key={r.key} className="flex max-w-3xl items-start gap-2.5">
            <input
              type="checkbox"
              className="mt-1"
              checked={c[r.key]}
              disabled={save.isPending}
              onChange={(e) => save.mutate({ [r.key]: e.target.checked })}
            />
            <Rule label={t(r.label)} help={t(r.help)} />
          </label>
        ) : (
          <Rule key={r.key} label={t(r.label)} help={t(r.help)} />
        ),
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}

function Rule({ label, help }: { label: string; help: string }) {
  return (
    <span className="flex flex-col gap-0.5">
      <span className="font-semibold">{label}</span>
      <span className="text-[13px] text-muted">{help}</span>
    </span>
  );
}
