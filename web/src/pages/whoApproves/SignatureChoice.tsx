// Cancelli di fase: serve una firma, o il cancello si apre da solo. È una scelta esplicita: togliere tutti i passi
// non vuol dire «nessuna firma», e una regola rimasta vuota non si pubblica.
import { useState } from "react";
import type { Rule, Step } from "../../api/whoApprovesApi";
import { useT } from "../../i18n/react";
import { withoutSignature, withSignature } from "./model";

export function SignatureChoice({
  rule,
  name,
  onChange,
}: {
  rule: Rule;
  /** Distingue i pulsanti delle regole di una stessa pagina. */
  name: string;
  onChange: (r: Rule) => void;
}) {
  const t = useT();
  // Chi cambia idea ritrova le firme che aveva scelto.
  const [before, setBefore] = useState<Step[]>([]);
  const choose = (automatic: boolean) => {
    if (automatic) setBefore(rule.steps);
    onChange(automatic ? withoutSignature(rule) : withSignature(rule, before));
  };
  return (
    <fieldset className="m-0 mb-2 flex max-w-2xl flex-col gap-1 border-0 p-0" data-testid="chi-approva-firma">
      <legend className="label mb-0.5 text-muted">{t("whoApproves.approva.automatic.legend")}</legend>
      {([false, true] as const).map((automatic) => (
        <label key={String(automatic)} className="flex min-h-[44px] items-start gap-2 text-[13px] md:min-h-0">
          <input
            type="radio"
            className="mt-0.5 shrink-0"
            name={`firma-${name}`}
            checked={!!rule.automatic === automatic}
            onChange={() => choose(automatic)}
          />
          {t(automatic ? "whoApproves.approva.automatic.none" : "whoApproves.approva.automatic.sign")}
        </label>
      ))}
      {rule.automatic && (
        <span className="text-[12.5px] text-muted">{t("whoApproves.approva.automatic.noDocuments")}</span>
      )}
    </fieldset>
  );
}
