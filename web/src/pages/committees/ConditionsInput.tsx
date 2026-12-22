// Le condizioni di un'approvazione una per una: il testo, chi la deve
// soddisfare e la scadenza. Senza responsabile la condizione va a chi ha chiesto l'approvazione.
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";
import type { ConditionInput } from "../../api/committeesApi";

export const emptyCondition = (): ConditionInput => ({ text: "" });

export function ConditionsInput({
  value,
  onChange,
}: {
  value: ConditionInput[];
  onChange: (v: ConditionInput[]) => void;
}) {
  const t = useT();
  const set = (i: number, c: ConditionInput) => onChange(value.map((x, j) => (j === i ? c : x)));
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0" data-testid="condizioni-input">
      <legend className="label mb-1 p-0">{t("committees.conditions.titolo")}</legend>
      <p className="m-0 text-[12.5px] text-muted">{t("committees.conditions.aiuto")}</p>
      <ol className="m-0 flex list-none flex-col gap-2.5 p-0">
        {value.map((c, i) => (
          <li key={i} className="flex min-w-0 flex-col gap-1.5 border-l-2 border-hair pl-2.5">
            <input
              className="field"
              aria-label={t("committees.conditions.testo", { n: i + 1 })}
              placeholder={t("committees.conditions.testo", { n: i + 1 })}
              value={c.text}
              maxLength={1000}
              onChange={(e) => set(i, { ...c, text: e.target.value })}
            />
            <div className="flex flex-wrap items-end gap-2">
              <label className="flex min-w-48 flex-1 flex-col gap-1 text-[12.5px]">
                <span className="text-muted">{t("committees.conditions.responsabile")}</span>
                <EntitySelect
                  kind="member"
                  className="field py-1"
                  noneLabel={t("committees.conditions.whoRequested")}
                  value={c.owner_id ?? ""}
                  onChange={(v) => set(i, { ...c, owner_id: v || undefined })}
                />
              </label>
              <label className="flex flex-col gap-1 text-[12.5px]">
                <span className="text-muted">{t("committees.conditions.scadenza")}</span>
                <input
                  className="field py-1"
                  type="date"
                  value={c.due ?? ""}
                  onChange={(e) => set(i, { ...c, due: e.target.value || undefined })}
                />
              </label>
              {value.length > 1 && (
                <button
                  type="button"
                  className="touch-44 inline-flex items-center text-[12px] text-muted underline hover:text-danger"
                  aria-label={t("committees.conditions.dropN", { n: i + 1 })}
                  onClick={() => onChange(value.filter((_, j) => j !== i))}
                >
                  {t("committees.conditions.drop")}
                </button>
              )}
            </div>
          </li>
        ))}
      </ol>
      {value.length < 20 && (
        <button
          type="button"
          className="touch-44 inline-flex items-center self-start text-[12.5px] text-accent underline"
          onClick={() => onChange([...value, emptyCondition()])}
        >
          {t("committees.conditions.add")}
        </button>
      )}
    </fieldset>
  );
}
