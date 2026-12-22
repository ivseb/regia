import { Select } from "../../components/select";
import { useState } from "react";
import type { ReactNode } from "react";
import type { Option } from "../../api/programsApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

export function useLabels() {
  const t = useT();
  return (key: string) => t(("programs." + key) as Key);
}
export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex min-w-0 flex-col gap-1 text-[13px] font-medium">
      {label}
      {children}
    </label>
  );
}
export function Choice({
  label,
  items,
  value,
  set,
  optional,
  name,
  empty,
}: {
  label: string;
  items: Option[];
  value?: string;
  set?: (id: string) => void;
  optional?: boolean;
  name?: string;
  empty?: string;
}) {
  const l = useLabels();
  const [local, setLocal] = useState("");
  const selected = value ?? local;
  return (
    <Field label={l(label)}>
      {name && <input type="hidden" name={name} value={selected} />}
      <Select
        aria-label={l(label)}
        className="field min-h-11 w-full"
        required={!optional}
        value={selected}
        onChange={(e) => (set ?? setLocal)(e.target.value)}
      >
        <option value="">{l(empty ?? (optional ? "none" : "choose"))}</option>
        {items.map((x) => (
          <option key={x.id} value={x.id}>
            {x.name}
          </option>
        ))}
      </Select>
    </Field>
  );
}
export function TextField({
  name,
  optional = false,
  type = "text",
  long = false,
}: {
  name: string;
  optional?: boolean;
  type?: string;
  long?: boolean;
}) {
  const l = useLabels();
  return (
    <Field label={l(name)}>
      {long ? (
        <textarea required={!optional} className="input w-full" name={name} rows={3} />
      ) : (
        <input className="input min-h-11 w-full" required={!optional} name={name} type={type} />
      )}
    </Field>
  );
}
export const panel = "grid min-w-0 gap-4 rounded-lg border border-rule p-4";
export const grid = "grid min-w-0 gap-3 sm:grid-cols-2";
