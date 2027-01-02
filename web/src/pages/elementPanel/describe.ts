// Le modifiche del pannello in parole, una riga ciascuna.
import type { VersionChanges } from "../../api/elementPanelApi";
import { tr } from "../../i18n/core.ts";
import { clean, describeDiff } from "../processEditor/model.ts";
import { linkSentence, listed, type Panel } from "./context.ts";
import { describeReviews, withoutReviews } from "./reviewWords.ts";
import { lockedFrom, mainPath, same } from "./model.ts";

const small = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

export function describeChanges(p: Panel, c: VersionChanges): string[] {
  const role = (k: string) => p.meta.roles.find((r) => r.key === k)?.name ?? k;
  const now = clean(p.s.def);
  const renames = new Map(
    Object.entries(p.s.renames).filter(([from]) => {
      // Una fase tolta porta i suoi elementi in un'altra che c'era già: non è un nome nuovo.
      const to = p.s.renames[from];
      return !p.base.def.phases.some((x) => same(x.name, to));
    }),
  );
  const out =
    JSON.stringify(clean(p.base.def)) === JSON.stringify(now)
      ? []
      : describeDiff(withoutReviews(p, clean(p.base.def)), withoutReviews(p, now), { role, renames });
  out.push(...describeReviews(p));
  const order = (names: string[], keep: string[]) => names.filter((n) => keep.some((k) => same(k, n))).join("|");
  const was = mainPath(p.base.def).map((x) => p.s.renames[x.name] ?? x.name);
  const is = mainPath(p.s.def).map((x) => x.name);
  if (order(was, is).toLowerCase() !== order(is, was).toLowerCase()) out.unshift(tr("elementPanel.diff.order"));
  const first = is[0] ?? "";
  for (const f of c.fields ?? []) {
    const name =
      p.s.fields.find((x) => x.key === f.key)?.name ?? p.base.fields.find((x) => x.key === f.key)?.name ?? f.key;
    if (f.new) out.push(tr("elementPanel.diff.newField", { name }));
    if (f.remove) out.push(tr("elementPanel.diff.removedField", { name }));
    if (f.name !== undefined)
      out.push(
        tr("elementPanel.diff.renamedField", { was: p.base.fields.find((x) => x.key === f.key)?.name ?? f.key, name }),
      );
    if (!f.rules || f.new) continue;
    const from = f.rules.required ? first : f.rules.required_from;
    const locked = lockedFrom(p.s.def, f.rules.editable_until ?? "");
    out.push(
      tr("elementPanel.diff.fieldRules", {
        name,
        from: from ? small(tr("elementPanel.requiredFrom", { phase: from })) : small(tr("elementPanel.optional")),
        lock: locked ? small(tr("elementPanel.lockedFrom", { phase: locked })) : small(tr("elementPanel.neverLocked")),
      }),
    );
  }
  for (const [k, until] of Object.entries(c.locks ?? {})) {
    const name = p.locks.find((l) => l.key === k)?.name ?? k;
    const phase = lockedFrom(p.s.def, until);
    out.push(phase ? tr("elementPanel.diff.locked", { name, phase }) : tr("elementPanel.diff.unlocked", { name }));
  }
  for (const [k, by] of Object.entries(c.corrections ?? {})) {
    const name = p.s.fields.find((x) => x.key === k)?.name ?? p.locks.find((l) => l.key === k)?.name ?? k;
    out.push(
      by.length
        ? tr("elementPanel.diff.fixInPlace", { name, who: listed(by.map(role)) })
        : tr("elementPanel.diff.fixGoBack", { name }),
    );
  }
  for (const l of c.links ?? []) {
    const link = p.s.links.find((x) => x.key === l.key);
    if (link)
      out.push(
        tr(l.enabled ? "elementPanel.diff.linkOn" : "elementPanel.diff.linkOff", { link: linkSentence(p, link) }),
      );
  }
  return out;
}
