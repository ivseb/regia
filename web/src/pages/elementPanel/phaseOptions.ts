// Le scelte di una fase sui dati: quali servono da lì in poi e quali da lì non si cambiano più.
import { tr } from "../../i18n/core.ts";
import type { BaseField, Panel } from "./context.ts";
import { lockedFrom, requiredFrom, same, setRequiredFrom, untilFor } from "./model.ts";
import type { Option } from "./parts";

const after = (p: Panel, v: string) => (v && !same(v, p.phase) ? tr("elementPanel.nowFrom", { phase: v }) : undefined);

export function requiredOptions(p: Panel, base: BaseField[], first: boolean): Option[] {
  const d = p.s.def;
  return [
    ...p.s.fields
      // Un valore calcolato non lo scrive nessuno.
      .filter((f) => f.type !== "computed")
      .map((f) => ({
        id: f.key,
        name: f.name,
        note: after(p, f.from),
        on: same(f.from, p.phase) && f.from !== "",
        pick: () =>
          p.edit((s) => {
            const x = s.fields.find((y) => y.key === f.key)!;
            x.from = same(x.from, p.phase) ? "" : p.phase;
          }),
      })),
    ...(first
      ? []
      : base
          .filter((b) => b.requirable)
          .map((b) => {
            const from = requiredFrom(d, b.key);
            const on = from !== "" && same(from, p.phase);
            return {
              id: b.key,
              name: b.name,
              note: after(p, from),
              on,
              pick: () =>
                p.edit((s) =>
                  setRequiredFrom(
                    s.def,
                    b.key,
                    { name: b.name, message: tr("elementPanel.needsMessage", { name: b.name }) },
                    on ? "" : p.phase,
                  ),
                ),
            };
          })),
  ];
}

export function lockedOptions(p: Panel, base: BaseField[]): Option[] {
  const d = p.s.def;
  const lockable = [
    ...(p.canFields ? p.s.fields.map((f) => ({ key: f.key, name: f.name, until: f.until, custom: true })) : []),
    ...base
      .filter((b) => b.lockable)
      .map((b) => ({ key: b.key, name: b.name, until: p.s.locks[b.key] ?? "", custom: false })),
  ];
  return lockable.map((f) => {
    const from = lockedFrom(d, f.until);
    const on = from !== "" && same(from, p.phase);
    const until = on ? "" : untilFor(d, p.phase);
    return {
      id: f.key,
      name: f.name,
      note: after(p, from),
      on,
      pick: () =>
        p.edit((s) => {
          if (f.custom) s.fields.find((y) => y.key === f.key)!.until = until;
          else s.locks[f.key] = until;
        }),
    };
  });
}
