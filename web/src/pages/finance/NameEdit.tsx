import { useState } from "react";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Field } from "./finance-parts";

type Named = { name: string; code: string | null; active: boolean };
type Patch = { name?: string; code?: string; active?: boolean };

/**
 * Nome e codice di una voce delle impostazioni: il codice serve a riconoscerla nei fogli importati. Una voce usata non si
 * elimina: si disattiva, e resta dov'è già scritta.
 */
export function NameEdit({
  item,
  label,
  pending,
  error,
  onSave,
  onCancel,
}: {
  item: Named;
  label: string;
  pending: boolean;
  error: unknown;
  onSave: (p: Patch) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [name, setName] = useState(item.name);
  const [code, setCode] = useState(item.code ?? "");
  return (
    <form
      className="flex flex-wrap items-end gap-2"
      aria-label={label}
      onSubmit={(e) => {
        e.preventDefault();
        onSave({ name, code });
      }}
    >
      <Field label={t("budget.fin.nome")}>
        <input className="field w-64" required autoFocus value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label={t("financeSettings.code")}>
        <input className="field w-28 font-mono" value={code} onChange={(e) => setCode(e.target.value.toUpperCase())} />
      </Field>
      <button className="btn btn-primary" disabled={pending}>
        {t("budget.fin.salva")}
      </button>
      <button type="button" className="btn" onClick={onCancel}>
        {t("budget.fin.annulla")}
      </button>
      <button type="button" className="btn ml-auto" disabled={pending} onClick={() => onSave({ active: !item.active })}>
        {item.active ? t("budget.fin.deactivate") : t("budget.fin.reactivate")}
      </button>
      <ErrorNote error={error} />
    </form>
  );
}

/** «Modifica» in fondo alla riga. */
export function EditLink({ label, onClick }: { label: string; onClick: () => void }) {
  const t = useT();
  return (
    <button type="button" className="touch-44 text-accent underline" aria-label={label} onClick={onClick}>
      {t("budget.fin.years.edit")}
    </button>
  );
}
