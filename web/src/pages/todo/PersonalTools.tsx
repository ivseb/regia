import { Link } from "@tanstack/react-router";
import { useId, useRef, useState } from "react";
import { availableTools, suggestedTools, toolLimit, toolPaths } from "./homeTools";
import { useT } from "../../i18n/react";
import { navPages } from "../../nav";
import { useMe } from "../../shell";
import { useTypeNames } from "../../api/typesApi";

export function PersonalTools({ profiles }: { profiles: string[] }) {
  const me = useMe().data;
  const titles = useTypeNames();
  const tenant = me?.active_tenant;
  if (!me || !tenant) return null;
  const labels = new Map<string, string>();
  for (const page of navPages(me, {}, titles)) {
    if (page.to && toolPaths.has(page.to) && !page.soon) labels.set(page.to, page.label);
  }
  if (!labels.size) return null;
  const key = ["regia.home", tenant.tenant_id, tenant.member_id, me.impersonated_by ? "preview" : "user"].join(".");
  return <Tools key={key} storage={me.impersonated_by ? null : key} labels={labels} profiles={profiles} />;
}

function Tools({
  labels,
  profiles,
  storage,
}: {
  labels: Map<string, string>;
  profiles: string[];
  storage: string | null;
}) {
  const t = useT();
  const id = useId();
  const toggle = useRef<HTMLButtonElement>(null);
  const [custom, setCustom] = useState<unknown>(() => {
    try {
      return storage ? JSON.parse(localStorage.getItem(storage) ?? "null") : null;
    } catch {
      return null;
    }
  });
  const [draft, setDraft] = useState<string[] | null>(null);
  const [temporary, setTemporary] = useState(false);
  const allowed = new Set(labels.keys());
  const personal = availableTools(custom, allowed);
  const suggested = suggestedTools(profiles, allowed);
  const links = personal.length ? personal : suggested;
  const selected = availableTools(draft, allowed);
  // Le scelte iniziali restano in alto e ferme durante la modifica, anche da tastiera.
  const options = new Set([...links, ...labels.keys()]);
  const close = () => {
    setDraft(null);
    toggle.current?.focus();
  };
  const save = (paths: string[] | null) => {
    setCustom(paths);
    try {
      if (storage && paths) localStorage.setItem(storage, JSON.stringify(paths));
      else if (storage) localStorage.removeItem(storage);
      setTemporary(!storage);
    } catch {
      setTemporary(true);
    }
    close();
  };
  if (!links.length && !profiles.length && !draft) return null;
  return (
    <div
      className="personal-tools"
      data-testid="strumenti"
      onKeyDown={(e) => {
        if (e.key === "Escape" && draft) {
          e.preventDefault();
          e.stopPropagation();
          close();
        }
      }}
    >
      <div className="personal-heading">
        <strong className="text-[14px]">{t("ux.tools")}</strong>
        <button
          type="button"
          ref={toggle}
          aria-controls={id}
          aria-expanded={!!draft}
          className="touch-44 text-[13px] font-semibold text-accent hover:underline"
          onClick={() => (draft ? close() : setDraft(links))}
        >
          {draft ? t("ux.cancelChoice") : t("ux.editTools")}
        </button>
      </div>
      {!draft && links.length > 0 && (
        <nav className="personal-links" aria-label={t("ux.tools")}>
          {links.map((to) => (
            <Link key={to} to={to as never} aria-label={t("ux.goTool", { label: labels.get(to)! })}>
              {labels.get(to)} <span aria-hidden="true">→</span>
            </Link>
          ))}
        </nav>
      )}
      <div id={id} hidden={!draft}>
        {draft && (
          <fieldset className="m-0 min-w-0 border-0 p-0">
            <legend className="mb-2 text-[13px] text-muted">
              {storage ? t("ux.editPrompt") : t("ux.localChoice")}
            </legend>
            <div className="personal-options">
              {[...options].map((path) => {
                const index = selected.indexOf(path);
                return (
                  <label key={path} data-checked={index >= 0}>
                    <input
                      type="checkbox"
                      className="size-5 shrink-0"
                      checked={index >= 0}
                      disabled={index < 0 && selected.length >= toolLimit}
                      onChange={() => setDraft(index < 0 ? [...selected, path] : selected.filter((s) => s !== path))}
                    />
                    {labels.get(path)}
                    {index >= 0 && (
                      <strong className="ml-auto" aria-hidden="true">
                        {index + 1}
                      </strong>
                    )}
                  </label>
                );
              })}
            </div>
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <button
                type="button"
                className="btn btn-primary"
                disabled={!selected.length}
                onClick={() => save(selected)}
              >
                {t("ux.apply")} ({selected.length}/{toolLimit})
              </button>
              <button type="button" className="btn btn-quiet" onClick={() => save(null)}>
                {t("ux.defaultChoice")}
              </button>
              {!selected.length && (
                <span role="status" className="text-[13px] text-muted">
                  {t("ux.editFirst")}
                </span>
              )}
            </div>
          </fieldset>
        )}
      </div>
      {temporary && (
        <span role="status" className="text-muted">
          {t("ux.localChoice")}
        </span>
      )}
    </div>
  );
}
