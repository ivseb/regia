import { lazy, Suspense, useState } from "react";
import type { FieldView } from "../fieldsApi";
import { useMe } from "../shell";
import { moduleOn } from "../modules";
import { useT } from "../i18n/react";

const Panel = lazy(() => import("./BriefPanel"));

export type BriefFields = { title: string; description: string; driver: string };
export type BriefProps = {
  portal?: boolean;
  project?: { ref?: string; onToggle?: (value: boolean) => void };
  targets?: FieldView[];
  onApply?: (fields: BriefFields, extra: Record<string, string>) => void;
  analysis?: { request: string; existing: Set<string>; refresh: () => void };
};

export function appendBrief<T extends BriefFields>(form: T, value: BriefFields): T {
  return {
    ...form,
    title: form.title.trim() ? form.title : value.title,
    driver: form.driver || value.driver,
    description: [form.description, value.description].filter(Boolean).join("\n\n"),
  };
}

export function appendBriefText(existing: Record<string, unknown>, extra: Record<string, string>) {
  const next = { ...existing };
  for (const [key, text] of Object.entries(extra)) {
    const old = next[key];
    if (!old) next[key] = text;
    else if (typeof old === "string" && !old.includes(text)) next[key] = old + "\n\n" + text;
  }
  return next;
}

export function BriefEntry(props: BriefProps) {
  const { data } = useMe();
  const t = useT();
  const tenant = data?.active_tenant;
  const [open, setOpen] = useState(false);
  if (!tenant || !moduleOn(data, props.project ? "projects" : "demand")) return null;
  const has = (p: string) => tenant.permissions.includes("*") || tenant.permissions.includes(p);
  const internal = !props.portal && moduleOn(data, "architecture") && has("element.read") && has("element.write");
  if (props.analysis && !internal) return null;
  if (props.project && !(has("element.read") && (has("element.write") || has("projects.plan")))) return null;
  const generation = moduleOn(data, "demand") && (has("element.write") || (!props.project && has("portal.submit")));
  const context = [
    props.project?.ref,
    tenant.tenant_id,
    tenant.member_id,
    internal,
    generation,
    props.analysis?.request,
  ].join("/");
  return (
    <section
      data-testid="brief"
      className="min-w-0 rounded-xl border border-hair border-l-4 border-l-accent bg-bg p-4 text-[14px] [overflow-wrap:anywhere]"
    >
      <div className="flex items-center justify-between gap-3">
        <div>
          <h3 className="m-0 text-[16px] font-bold">
            {props.project
              ? t(props.project.ref ? "lavoro.br.p.attach" : "lavoro.br.p.project")
              : props.analysis
                ? t("lavoro.br.analysis")
                : t("lavoro.br.entry")}
          </h3>
          <p className="mt-1 mb-0 text-muted">
            {props.project ? t("lavoro.br.p.introP") : props.analysis ? t("lavoro.br.introA") : t("lavoro.br.intro")}
          </p>
        </div>
        <button
          className="btn touch-44"
          type="button"
          aria-expanded={open}
          onClick={() => {
            setOpen(!open);
            props.project?.onToggle?.(!open);
          }}
        >
          {open ? t("lavoro.br.close") : t("lavoro.br.open")}
        </button>
      </div>
      {open && (
        <Suspense fallback={<p role="status">{t("lavoro.br.busy")}</p>}>
          <Panel
            key={context}
            {...props}
            tenant={tenant.tenant_id}
            internal={internal}
            generation={generation}
            done={() => setOpen(false)}
          />
        </Suspense>
      )}
    </section>
  );
}
