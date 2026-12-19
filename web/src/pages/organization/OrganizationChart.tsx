import { useState } from "react";
import { Link } from "@tanstack/react-router";
import type { OrgUnitNode } from "../../api";
import { useT } from "../../i18n/react";
import { useLabels } from "../programs/Fields";
import { UnitAccess } from "./UnitAccess";
import { UnitAssignments } from "./UnitAssignments";

type Props = {
  items: OrgUnitNode[];
  admin: boolean;
  canEdit: boolean;
  onAction: (unit: string, kind: "add" | "edit" | "move" | "people") => void;
};

export function OrganizationChart({ items, admin, canEdit, onAction }: Props) {
  const t = useT(),
    l = useLabels();
  const [focus, setFocus] = useState("");
  const [text, search] = useState("");
  const query = text.trim().toLowerCase();
  const byID = new Map(items.map((u) => [u.id, u]));
  const unit = byID.get(focus);
  const parents: OrgUnitNode[] = [];
  for (let parent = unit?.parent_id; parent;) {
    const node = byID.get(parent);
    if (!node || parents.includes(node)) break;
    parents.unshift(node);
    parent = node.parent_id;
  }
  const nodes = items.filter((u) =>
    query
      ? [u.name, u.code, u.manager_name].some((s) => s?.toLowerCase().includes(query))
      : unit
        ? u.parent_id === unit.id
        : !u.parent_id || !byID.has(u.parent_id),
  );
  const open = (id: string) => {
    search("");
    setFocus(id);
  };
  const describe = (u: OrgUnitNode) => (
    <>
      <span className="text-xs font-medium text-muted">
        {t(`budget.org.kind.${u.kind}`)}
        {u.code && " · " + u.code}
      </span>
      <strong className="break-words text-base">{u.name}</strong>
      <span className="text-sm">{u.manager_name || t("budget.org.noManager")}</span>
      <span className="text-xs text-muted">
        {t("budget.org.peopleCount", { count: u.members })}
        {u.children > 0 && " · " + l("branch") + " " + u.children}
      </span>
    </>
  );
  return (
    <section aria-label={t("programs.orgChart")} className="grid min-w-0 gap-4 rounded-xl border border-hair px-4 py-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1 basis-64">
          <h2 className="m-0 text-lg font-bold">{l("orgChart")}</h2>
          {admin && <p className="m-0 mt-1 text-sm text-muted">{l("orgIntro")}</p>}
        </div>
        <input
          aria-label={t("programs.directory")}
          className="field min-h-11 w-full sm:max-w-72"
          type="search"
          placeholder={t("programs.unitSearch")}
          value={text}
          onChange={(e) => search(e.target.value)}
        />
      </div>
      <div className="rounded-xl bg-sel/40 p-3 sm:p-5">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <button className="btn min-h-11" onClick={() => open("")}>
            {l("root")}
          </button>
          {!query &&
            parents.map((p) => (
              <span className="flex items-center gap-2" key={p.id}>
                <span aria-hidden>›</span>
                <button className="min-h-11 text-accent underline" onClick={() => open(p.id)}>
                  {p.name}
                </button>
              </span>
            ))}
        </div>
        {!query && unit && (
          <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-xl border-2 border-accent bg-bg p-4">
            <div aria-live="polite" className="grid gap-1">
              {describe(unit)}
            </div>
            {unit.kind === "supplier" ? (
              <Link
                to="/settings/suppliers"
                search={{ sel: unit.id }}
                className="btn btn-primary min-h-11"
                aria-label={t("budget.org.supplierOpenOf", { name: unit.name })}
              >
                {t("budget.org.supplierOpen")}
              </Link>
            ) : (
              <div className="flex flex-wrap gap-2">
                <button className="btn btn-primary min-h-11" onClick={() => onAction(unit.id, "people")}>
                  {l("unitMembership")}
                </button>
                {canEdit && (
                  <>
                    <button className="btn min-h-11" onClick={() => onAction(unit.id, "edit")}>
                      {l("adjust")}
                    </button>
                    <button className="btn min-h-11" onClick={() => onAction(unit.id, "add")}>
                      {t("budget.org.addChild")}
                    </button>
                    <button className="btn min-h-11" onClick={() => onAction(unit.id, "move")}>
                      {t("budget.org.move")}
                    </button>
                  </>
                )}
              </div>
            )}
          </div>
        )}
        {nodes.length > 0 ? (
          <div
            className={
              query ? "grid gap-3 pt-3 sm:grid-cols-2 lg:grid-cols-3" : "ml-6 grid border-l-2 border-rule pt-3"
            }
          >
            {nodes.map((u) => (
              <div
                key={u.id}
                className={
                  query
                    ? ""
                    : "relative py-1.5 pl-5 before:absolute before:left-0 before:top-1/2 before:w-5 before:border-t-2 before:border-rule"
                }
              >
                <button
                  className="flex h-full w-full items-center justify-between gap-3 rounded-lg border border-hair bg-bg px-4 py-3 text-left hover:border-accent hover:shadow-sm"
                  onClick={() => open(u.id)}
                >
                  <span className="grid min-w-0 flex-1 gap-1 sm:grid-cols-2 sm:items-center">
                    {describe(u)}
                    {query && <small className="text-muted sm:col-span-2">{u.path}</small>}
                  </span>
                  <span aria-hidden className="text-2xl text-accent">
                    ›
                  </span>
                </button>
              </div>
            ))}
          </div>
        ) : (
          query && <p role="status">{l("noBranch")}</p>
        )}
      </div>
      {!query && unit && !unit.archived && <UnitAssignments key={"a" + unit.id} unit={unit} admin={admin} />}
      {!query && unit && admin && !unit.archived && (
        <UnitAccess key={unit.id} unit={unit} parents={parents.map((x) => x.id)} />
      )}
    </section>
  );
}
