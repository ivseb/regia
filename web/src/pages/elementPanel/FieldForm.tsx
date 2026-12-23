// Nome, tipo e valori di un dato aggiunto dall'organizzazione.
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { DATA_TYPE_LABELS, type DataType } from "../../api/fieldsApi";
import { useT } from "../../i18n/react";
import type { Panel } from "./context";
import type { CustomField } from "./model";
import { Options } from "./parts";

/** I tipi che si creano da qui; per gli altri (importi, formule, gruppi) c'è la pagina dei campi. */
const TYPES: DataType[] = ["string", "text", "integer", "decimal", "date", "boolean", "enum", "member"];

export function FieldForm({
  p,
  f,
  change,
}: {
  p: Panel;
  f: CustomField;
  change: (fn: (f: CustomField) => void) => void;
}) {
  const t = useT();
  const name = useRef<HTMLInputElement>(null);
  const [values, setValues] = useState(f.values.join(", "));
  useEffect(() => {
    if (!f.isNew) return;
    name.current?.focus();
    name.current?.select();
  }, [f.isNew]);
  return (
    <div className="my-1 flex flex-col gap-3 bg-side p-3">
      <label className="flex max-w-[440px] flex-col gap-1">
        <span className="label">{t("elementPanel.fieldName")}</span>
        <input
          ref={name}
          className="field"
          value={f.name}
          maxLength={80}
          onChange={(e) => change((x) => (x.name = e.target.value))}
        />
      </label>
      {f.isNew && (
        <Options
          ask={t("elementPanel.fieldType")}
          options={TYPES.map((k) => ({
            id: k,
            name: DATA_TYPE_LABELS[k] ?? k,
            on: f.type === k,
            pick: () => change((x) => (x.type = k)),
          }))}
        />
      )}
      {f.isNew && f.type === "enum" && (
        <label className="flex max-w-[440px] flex-col gap-1">
          <span className="label">{t("elementPanel.fieldValues")}</span>
          <input
            className="field"
            value={values}
            onChange={(e) => {
              setValues(e.target.value);
              const list = e.target.value.split(",").map((v) => v.trim());
              change((x) => (x.values = [...new Set(list.filter(Boolean))]));
            }}
          />
        </label>
      )}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
        <button
          type="button"
          className="btn"
          onClick={() => p.edit((s) => (s.fields = s.fields.filter((x) => x.key !== f.key)))}
        >
          {t("elementPanel.removeField")}
        </button>
        {!f.isNew && <span className="text-[13px] text-muted">{t("elementPanel.removeFieldNote")}</span>}
        {!f.isNew && (
          <Link
            to="/settings/fields"
            search={{ field: f.key }}
            className="inline-flex min-h-11 items-center font-semibold text-accent hover:underline"
          >
            {t("elementPanel.moreFieldSettings")}
          </Link>
        )}
      </div>
    </div>
  );
}
