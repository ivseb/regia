// Gli avvisi di ruoli incompatibili: chi li avrebbe e con quale altro ruolo, per nome.
import type { SeparationWarning } from "../../api/separationApi";
import { useT } from "../../i18n/react";

export function SeparationWarnings({ warnings, role }: { warnings: SeparationWarning[]; role?: string }) {
  const t = useT();
  if (warnings.length === 0) return null;
  return (
    <div className="border-l-2 border-flag pl-3 text-[13px]" role="status" data-testid="avviso-separazione">
      <p className="m-0 font-semibold">{t("separation.warn.title")}</p>
      <ul className="m-0 list-none p-0">
        {warnings.map((w) => (
          <li key={`${w.params.member_id}-${w.params.other}`}>
            {t("separation.warn.item", { member: w.params.member, other: w.params.other, role: role ?? w.params.role })}
          </li>
        ))}
      </ul>
    </div>
  );
}
