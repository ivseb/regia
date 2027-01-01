import { useN } from "./notebook";

/** Prima del salvataggio si indica anche chi può leggere la fonte per il proprio ruolo. */
export function PersonalSource({ value, change }: { value: boolean; change: (v: boolean) => void }) {
  const t = useN();
  return (
    <label className="ds-check">
      <input type="checkbox" checked={value} onChange={(ev) => change(ev.target.checked)} />
      {t("personalVisibility")}
    </label>
  );
}
