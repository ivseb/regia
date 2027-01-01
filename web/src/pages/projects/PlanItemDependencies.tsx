import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Dep, DepKind, PlanItemView } from "../../api/projectsApi";

const DEP_KINDS: DepKind[] = ["fs", "ss", "ff"];

function lagDays(input: string) {
  return Math.max(0, Math.min(365, Math.trunc(Number(input) || 0)));
}

type DependencyProps = {
  item: PlanItemView;
  others: { id: string; key: string; title: string }[];
  busy: boolean;
  onSave: (deps: Dep[]) => void;
};

// La bozza resta intatta se si aggiorna un altro dato della voce.
// Il cambio di voce o delle dipendenze salvate avvia una nuova modifica.
export function Dependencies(props: DependencyProps) {
  const saved = JSON.stringify(props.item.deps);
  return <DependencyEditor key={props.item.id + saved} saved={saved} {...props} />;
}

function DependencyEditor({ item, others, busy, onSave, saved }: DependencyProps & { saved: string }) {
  const t = useT();
  const [deps, setDeps] = useState<Dep[]>(item.deps);
  const [pick, setPick] = useState("");
  const [kind, setKind] = useState<DepKind>("fs");
  const [lag, setLag] = useState("0");
  const dirty = JSON.stringify(deps) !== saved;
  const label = (id: string) => others.find((o) => o.id === id);
  const free = others.filter((o) => !deps.some((d) => d.id === o.id));
  const lagN = lagDays(lag);
  const setDep = (id: string, p: Partial<Dep>) => setDeps(deps.map((d) => (d.id === id ? { ...d, ...p } : d)));
  const canEdit = item.can_edit;
  if (!canEdit && deps.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("projects.voci.deps.title")}>
      <SectionTitle>{t("projects.voci.deps.title")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {deps.map((d) => {
          const o = label(d.id);
          return (
            <li
              key={d.id}
              className="grid grid-cols-1 gap-2 border-b border-hair py-2 sm:grid-cols-[minmax(0,1fr)_170px_90px_auto] sm:items-center sm:gap-3"
            >
              {o ? (
                <Link
                  to="/e/$key"
                  params={{ key: o.key }}
                  className="min-w-0 truncate text-accent no-underline hover:underline"
                >
                  {o.key} · {o.title}
                </Link>
              ) : (
                <span className="text-muted">{d.id}</span>
              )}
              {canEdit ? (
                <>
                  <Select
                    className="field"
                    aria-label={t("projects.voci.deps.kindLabel")}
                    value={d.kind}
                    onChange={(e) => setDep(d.id, { kind: e.target.value as DepKind })}
                  >
                    {DEP_KINDS.map((k) => (
                      <option key={k} value={k}>
                        {t(`projects.voci.deps.kind.${k}`)}
                      </option>
                    ))}
                  </Select>
                  <input
                    type="number"
                    min={0}
                    max={365}
                    className="field tabular"
                    aria-label={t("projects.voci.deps.lag")}
                    title={t("projects.voci.deps.lag")}
                    value={d.lag}
                    onChange={(e) => setDep(d.id, { lag: lagDays(e.target.value) })}
                  />
                  <button
                    type="button"
                    className="btn btn-quiet touch-44"
                    aria-label={t("projects.voci.deps.remove", { key: o?.key ?? d.id })}
                    onClick={() => setDeps(deps.filter((x) => x.id !== d.id))}
                  >
                    ×
                  </button>
                </>
              ) : (
                <>
                  <span>{t(`projects.voci.deps.kind.${d.kind}`)}</span>
                  <span className="tabular">{d.lag > 0 ? `+${d.lag}` : ""}</span>
                </>
              )}
            </li>
          );
        })}
      </ul>
      {canEdit && (
        <>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-[minmax(0,1fr)_170px_90px_auto] sm:items-end sm:gap-3">
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.pick")}</span>
              <Select className="field" value={pick} onChange={(e) => setPick(e.target.value)}>
                <option value="">{t("projects.voci.deps.pickNone")}</option>
                {free.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.key} · {o.title}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.kindLabel")}</span>
              <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as DepKind)}>
                {DEP_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {t(`projects.voci.deps.kind.${k}`)}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("projects.voci.deps.lag")}</span>
              <input
                type="number"
                min={0}
                max={365}
                className="field tabular"
                value={lag}
                onChange={(e) => setLag(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn touch-44"
              disabled={!pick}
              onClick={() => {
                setDeps([...deps, { id: pick, kind, lag: lagN }]);
                setPick("");
                setLag("0");
              }}
            >
              {t("projects.voci.deps.add")}
            </button>
          </div>
          <button
            type="button"
            className="btn btn-primary touch-44 self-start"
            disabled={busy || !dirty}
            onClick={() => onSave(deps)}
          >
            {t("projects.voci.deps.save")}
          </button>
        </>
      )}
    </section>
  );
}
