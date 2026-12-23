// Il modulo di un'azione di una regola, disegnato dallo schema che il server registra.
import { useState, type ReactNode } from "react";
import type { ActionSchema, ProcessMeta, RuleAction } from "../../api";
import { EntitySelect, Select } from "../../components/select";
import { useT } from "../../i18n/react";
export function Field({ label, children, hint }: { label: string; children: ReactNode; hint?: ReactNode }) {
  return (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      {children}
      {hint && <span className="text-[11.5px] text-muted">{hint}</span>}
    </label>
  );
}

/** Un'azione di una regola: modulo dallo schema registrato, oppure chiave/valore per i tipi sconosciuti. */
export function ActionEditor({
  action,
  schema,
  schemas,
  meta,
  phases,
  onChange,
  onRemove,
}: {
  action: RuleAction;
  schema: ActionSchema | undefined;
  schemas: ActionSchema[];
  meta: ProcessMeta;
  phases: string[];
  onChange: (a: RuleAction) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const a = action as Record<string, unknown>;
  const setKey = (k: string, v: unknown) => {
    const n = { ...a };
    if (v === "" || v === undefined || v === false) delete n[k];
    else n[k] = v;
    onChange(n as RuleAction);
  };
  const oneOf = schema?.one_of ?? [];
  const [pick, setPick] = useState<string | undefined>(undefined);
  // Alternativa scelta: quella valorizzata, altrimenti quella indicata con il pulsante di scelta.
  const chosen = oneOf.find((k) => a[k] !== undefined && a[k] !== "") ?? pick ?? oneOf[0];
  const input = (f: ActionSchema["fields"][number]) => {
    const v = a[f.key];
    const label = { "aria-label": f.name };
    switch (f.kind) {
      case "role":
        return (
          <Select
            {...label}
            className="field py-1.5"
            value={String(v ?? "")}
            onChange={(e) => setKey(f.key, e.target.value)}
          >
            <option value="">{t("settings.common.choose")}</option>
            {meta.roles.map((r) => (
              <option key={r.key} value={r.key}>
                {r.name}
              </option>
            ))}
          </Select>
        );
      case "group":
        return (
          <Select
            {...label}
            className="field py-1.5"
            value={String(v ?? "")}
            onChange={(e) => setKey(f.key, e.target.value)}
          >
            <option value="">{t("settings.common.choose")}</option>
            {v !== undefined && v !== "" && !meta.groups.some((g) => g.name === v) && (
              <option value={String(v)}>{t("settings.processEditor.missingName", { name: String(v) })}</option>
            )}
            {meta.groups.map((g) => (
              <option key={g.key} value={g.name}>
                {g.name}
              </option>
            ))}
          </Select>
        );
      case "member":
        return (
          <EntitySelect
            kind="member"
            noneLabel={t("settings.common.choose")}
            {...label}
            className="field py-1.5"
            value={String(v ?? "")}
            onChange={(v) => setKey(f.key, v)}
          />
        );
      case "phase":
        return (
          <Select
            {...label}
            className="field py-1.5"
            value={String(v ?? "")}
            onChange={(e) => setKey(f.key, e.target.value)}
          >
            <option value="">{t("settings.common.choose")}</option>
            {phases.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </Select>
        );
      case "bool":
        return null;
      default:
        return (
          <input
            {...label}
            className="field py-1.5"
            value={String(v ?? "")}
            onChange={(e) => setKey(f.key, e.target.value)}
          />
        );
    }
  };
  return (
    <div className="flex flex-col gap-2 border-l-2 border-hair pl-3">
      <div className="flex items-center gap-2">
        <Select
          aria-label={t("settings.processEditor.actionType")}
          className="field w-auto py-1.5"
          value={action.kind}
          onChange={(e) => onChange({ kind: e.target.value })}
        >
          {!schema && (
            <option value={action.kind}>{t("settings.processEditor.undescribedKind", { name: action.kind })}</option>
          )}
          {schemas.map((s) => (
            <option key={s.kind} value={s.kind}>
              {s.name}
            </option>
          ))}
        </Select>
        <button type="button" className="ml-auto text-[12.5px] text-danger hover:underline" onClick={onRemove}>
          {t("settings.common.drop")}
        </button>
      </div>
      {schema?.description && <span className="text-[12px] text-muted">{schema.description}</span>}
      {schema ? (
        <>
          {schema.fields
            .filter((f) => !oneOf.includes(f.key))
            .map((f) =>
              f.kind === "bool" ? (
                <label key={f.key} className="inline-flex items-center gap-2 text-[13px]" title={f.help}>
                  <input type="checkbox" checked={!!a[f.key]} onChange={(e) => setKey(f.key, e.target.checked)} />
                  {f.name}
                </label>
              ) : (
                <Field
                  key={f.key}
                  label={f.name + (f.required ? "" : t("settings.processEditor.notRequired"))}
                  hint={f.help}
                >
                  {input(f)}
                </Field>
              ),
            )}
          {oneOf.length > 0 && (
            <div className="flex flex-col gap-1.5">
              <div
                className="flex flex-wrap gap-4 text-[13px]"
                role="radiogroup"
                aria-label={t("settings.processEditor.assignTo")}
              >
                {oneOf.map((k) => (
                  <label key={k} className="inline-flex items-center gap-1.5">
                    <input
                      type="radio"
                      checked={chosen === k}
                      onChange={() => {
                        // Il valore si sceglie subito dopo, nel campo che compare.
                        const n = { ...a };
                        for (const o of oneOf) delete n[o];
                        setPick(k);
                        onChange(n as RuleAction);
                      }}
                    />
                    {schema.fields.find((f) => f.key === k)?.name ?? k}
                  </label>
                ))}
              </div>
              {chosen &&
                schema.fields.find((f) => f.key === chosen) &&
                input(schema.fields.find((f) => f.key === chosen)!)}
            </div>
          )}
        </>
      ) : (
        <GenericAction action={a} onChange={(n) => onChange(n as RuleAction)} />
      )}
    </div>
  );
}

/** Modulo generico chiave/valore per i tipi di azione che l'editor non conosce. */
function GenericAction({
  action,
  onChange,
}: {
  action: Record<string, unknown>;
  onChange: (a: Record<string, unknown>) => void;
}) {
  const t = useT();
  const entries = Object.entries(action).filter(([k]) => k !== "kind");
  const [newKey, setNewKey] = useState("");
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-[12px] text-muted">{t("settings.processEditor.actionTypeWithout")}</span>
      {entries.map(([k, v]) => (
        <div key={k} className="flex items-center gap-1.5">
          <span className="w-32 shrink-0 min-w-0 [overflow-wrap:anywhere] font-mono text-[12px]">{k}</span>
          <input
            className="field py-1"
            aria-label={t("settings.processEditor.valueOf", { key: k })}
            value={typeof v === "string" ? v : JSON.stringify(v)}
            onChange={(e) => {
              let val: unknown = e.target.value;
              if (val === "true" || val === "false") val = val === "true";
              onChange({ ...action, [k]: val });
            }}
          />
          <button
            type="button"
            className="btn px-2 py-1"
            aria-label={t("settings.common.removeNamed", { name: k })}
            onClick={() => {
              const n = { ...action };
              delete n[k];
              onChange(n);
            }}
          >
            ×
          </button>
        </div>
      ))}
      <div className="flex items-center gap-1.5">
        <input
          className="field w-40 py-1 font-mono text-[12px]"
          placeholder={t("settings.processEditor.newKey")}
          value={newKey}
          onChange={(e) => setNewKey(e.target.value.trim())}
        />
        <button
          type="button"
          className="btn px-2.5 py-1"
          disabled={!newKey || newKey === "kind" || newKey in action}
          onClick={() => {
            onChange({ ...action, [newKey]: "" });
            setNewKey("");
          }}
        >
          {t("settings.common.add")}
        </button>
      </div>
    </div>
  );
}
