import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { financeApi, type FinOverview } from "../../api";
import { OptionSelect } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { Field } from "../budget/budget-ui";
import { useInvalidate } from "./finance-parts";
import { parseThresholds } from "./settings-model";

/** Quando avvisare che i soldi finiscono e con che cosa il Portafoglio confronta le richieste. */
export function AlertSettings({ ov }: { ov: FinOverview }) {
  const t = useT();
  const invalidate = useInvalidate();
  // La categoria delle ore serve solo a dare un costo al timesheet.
  const hours = moduleOn(useMe().data, "timesheet");
  const { settings, can_write: w } = ov;
  const [labor, setLabor] = useState(settings.labor_category_id ?? "");
  const [basis, setBasis] = useState(settings.portfolio_basis);
  const [text, setText] = useState(settings.alert_thresholds.join(", "));
  const thresholds = parseThresholds(text);
  const save = useMutation({
    mutationFn: () =>
      financeApi.saveSettings({
        labor_category_id: labor || undefined,
        portfolio_basis: basis,
        alert_thresholds: thresholds ?? undefined,
      }),
    onSuccess: invalidate,
  });
  const dirty =
    labor !== (settings.labor_category_id ?? "") ||
    basis !== settings.portfolio_basis ||
    text !== settings.alert_thresholds.join(", ");
  return (
    <section className="flex flex-col gap-3" aria-label={t("financeSettings.alerts")}>
      <SectionTitle>{t("financeSettings.alerts")}</SectionTitle>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 lg:items-start">
          <Field label={t("financeSettings.thresholds")}>
            <input
              className="field"
              disabled={!w}
              value={text}
              aria-invalid={thresholds == null}
              onChange={(e) => setText(e.target.value)}
            />
            <span className={`text-[12px] ${thresholds == null ? "text-danger" : "text-muted"}`}>
              {t(thresholds == null ? "financeSettings.thresholdsBad" : "financeSettings.thresholdsHelp")}
            </span>
          </Field>
          <Field label={t("financeSettings.basis")}>
            <OptionSelect
              disabled={!w}
              value={basis}
              onChange={(v) => setBasis(v as typeof basis)}
              options={(["residual", "envelope"] as const).map((v) => ({
                value: v,
                label: t(`financeSettings.basis.${v}`),
              }))}
            />
          </Field>
          {hours && (
            <Field label={t("financeSettings.hours")}>
              <OptionSelect
                disabled={!w}
                value={labor}
                onChange={setLabor}
                options={ov.categories.map((c) => ({ value: c.id, label: c.name }))}
              />
            </Field>
          )}
        </div>
        {w && (
          <div className="flex items-center gap-3">
            <button className="btn btn-primary" disabled={save.isPending || !dirty || thresholds == null}>
              {t("budget.fin.salva")}
            </button>
            {save.isSuccess && !dirty && (
              <span role="status" className="text-[12.5px] text-ok">
                {t("budget.settings.saved")}
              </span>
            )}
          </div>
        )}
        <ErrorNote error={save.error} />
      </form>
    </section>
  );
}
