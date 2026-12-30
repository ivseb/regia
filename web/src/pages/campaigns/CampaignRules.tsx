import { useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type CampagnaPagina, type CampaignRules as Rules } from "../../api/campagnaApi";

const RULES: { key: keyof Rules; label: Key; help: Key }[] = [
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
  const shown = editable ? RULES : RULES.filter((r) => c[r.key]);
  if (shown.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.rules.title")} data-testid="campaign-rules">
      <SectionTitle>{t("campaign.rules.title")}</SectionTitle>
      {editable && <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.rules.help")}</p>}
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
