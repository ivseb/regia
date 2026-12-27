// «Unità responsabile» quando si crea un elemento: senza, l'elemento non sarebbe di nessuno. Con un solo reparto la
// risposta è già proposta, con più d'uno la sceglie la persona, e si può dire che è di tutti. Dove l'organizzazione non
// ha divisioni o reparti la domanda non compare.
import { useState } from "react";
import { useMe } from "../shell";
import { useT } from "../i18n/react";
import { EntitySelect } from "./select";

/** Risposta «di tutti» nelle organizzazioni senza una società in cima: non corrisponde a un'unità. */
const EVERYONE = "everyone";

export type OwnerUnit = {
  /** La domanda va fatta. */
  asks: boolean;
  /** L'unità scelta, da mandare al server; manca se l'elemento è di tutti o la domanda non si fa. */
  unitId: string | undefined;
  /** La domanda si fa e non ha ancora una risposta. */
  missing: boolean;
  value: string;
  set: (value: string) => void;
};

export function useOwnerUnit(): OwnerUnit {
  const units = useMe().data?.active_tenant?.owner_units;
  const [chosen, set] = useState<string>();
  const value = chosen ?? (units?.mine.length === 1 ? units.mine[0].id : "");
  return {
    asks: !!units,
    unitId: units && value && value !== EVERYONE ? value : undefined,
    missing: !!units && !value,
    value,
    set,
  };
}

export function OwnerUnitField({
  unit,
  optional,
  restricted,
  className = "",
}: {
  unit: OwnerUnit;
  /** Per un incidente: si registra subito, l'unità si può dire dopo. */
  optional?: boolean;
  /** Rischi e incidenti: per leggerli serve il permesso sul registro, l'unità da sola non basta. */
  restricted?: boolean;
  className?: string;
}) {
  const t = useT();
  const units = useMe().data?.active_tenant?.owner_units;
  if (!unit.asks || !units) return null;
  const everyone = units.company_id || EVERYONE;
  const quick = [...(units.mine.length > 1 ? units.mine : []), { id: everyone, name: t("ownerUnit.everyone") }].filter(
    (u) => u.id !== unit.value,
  );
  const hint = restricted
    ? "ownerUnit.restricted"
    : unit.value === everyone
      ? "ownerUnit.everyoneHint"
      : "ownerUnit.hint";
  return (
    <div className={`flex min-w-0 flex-col gap-1 ${className}`} data-testid="owner-unit">
      <span className="label">{t("assignments.sharing.owner")}</span>
      {unit.value === EVERYONE ? (
        <p className="field m-0">{t("ownerUnit.everyone")}</p>
      ) : (
        <EntitySelect
          kind="unit"
          className="field"
          aria-label={t("assignments.sharing.owner")}
          required={!optional}
          placeholder={t("ownerUnit.choose")}
          noneLabel={optional ? t("ownerUnit.later") : undefined}
          value={unit.value}
          onChange={(v: string) => unit.set(v)}
        />
      )}
      <div className="flex flex-wrap gap-x-3">
        {quick.map((u) => (
          <button key={u.id} type="button" className="text-[12.5px] underline" onClick={() => unit.set(u.id)}>
            {u.name}
          </button>
        ))}
        {unit.value === EVERYONE && (
          <button type="button" className="text-[12.5px] underline" onClick={() => unit.set("")}>
            {t("ownerUnit.choose")}
          </button>
        )}
      </div>
      <span className="text-[12px] text-muted">{t(hint)}</span>
    </div>
  );
}
