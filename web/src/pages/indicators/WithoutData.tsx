import { Link } from "@tanstack/react-router";
import type { Indicator } from "../../api/indicatorsApi";
import { useT } from "../../i18n/react";
import { reasonWithoutData } from "./shared";

/**
 * Gli indicatori che non hanno ancora un valore, in fondo e in breve: una scheda grande con un trattino sembra un
 * problema. Chi configura legge anche che cosa manca; agli altri un indicatore da completare non dice niente.
 */
export function WithoutData({ items, canConfigure }: { items: Indicator[]; canConfigure: boolean }) {
  const t = useT();
  const shown = canConfigure ? items : items.filter((i) => i.missing.length === 0 && i.unavailable.length === 0);
  if (shown.length === 0) return null;
  return (
    <section
      className="flex flex-col gap-1.5 border-t border-hair pt-4 text-[13px]"
      data-testid="indicatori-senza-dati"
    >
      <p className="m-0 font-semibold">{t("indicators.withoutData")}</p>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-muted">
        {shown.map((i) => (
          <li key={i.id} data-key={i.key}>
            {i.name}
            {canConfigure && ` · ${reasonWithoutData(i, t) ?? ""}`}
          </li>
        ))}
      </ul>
      {canConfigure && shown.some((i) => i.missing.length > 0) && (
        <Link to="/settings/indicators" className="touch-44 text-accent underline">
          {t("indicators.completeThem")}
        </Link>
      )}
    </section>
  );
}
