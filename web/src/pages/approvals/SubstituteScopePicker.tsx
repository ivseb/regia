// Cosa passa al sostituto: le sole approvazioni, oppure tutti gli incarichi di chi si assenta
// (mai i poteri d'amministratore né la gestione degli accessi: lo garantisce il server).
import { useT } from "../../i18n/react";
import type { DelegationScope } from "../../api/substitutesApi";

const SCOPES: DelegationScope[] = ["approvals", "all"];

export function SubstituteScopePicker({
  value,
  onChange,
  otherName,
}: {
  value: DelegationScope;
  onChange: (s: DelegationScope) => void;
  otherName?: string;
}) {
  const t = useT();
  const hint = (s: DelegationScope) =>
    otherName
      ? t(s === "all" ? "substitutes.scope.all.hintOther" : "substitutes.scope.scopeOther", { name: otherName })
      : t(s === "all" ? "substitutes.scope.all.hint" : "substitutes.scope.approvals.hint");
  return (
    <fieldset className="m-0 flex flex-col gap-2 border-0 p-0" data-testid="sostituti-ambito">
      <legend className="label mb-1">{t("substitutes.form.scope")}</legend>
      {SCOPES.map((s) => (
        <label key={s} className="flex items-start gap-2">
          <input
            type="radio"
            name="substitute-scope"
            className="mt-1"
            value={s}
            checked={value === s}
            onChange={() => onChange(s)}
          />
          <span>
            <span className="font-semibold">{t(`substitutes.scope.${s}.label`)}</span>{" "}
            <span className="text-muted">{hint(s)}</span>
          </span>
        </label>
      ))}
    </fieldset>
  );
}
