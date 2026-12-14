import { lazy, Suspense, useState } from "react";
import { useMe } from "../shell";
import { moduleOn } from "../modules";
import { useT } from "../i18n/react";

const Panel = lazy(() => import("./BriefPanel"));

export type BriefFields = { title: string; description: string; driver: string };
export type BriefProps = {
  portal?: boolean;
  onApply?: (fields: BriefFields) => void;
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

export function BriefEntry(props: BriefProps) {
  const { data } = useMe();
  const t = useT();
  const tenant = data?.active_tenant;
  const [open, setOpen] = useState(false);
  if (!tenant || !moduleOn(data, "demand")) return null;
  const has = (p: string) => tenant.permissions.includes("*") || tenant.permissions.includes(p);
  const internal = !props.portal && moduleOn(data, "architecture") && has("element.read") && has("element.write");
  if (props.analysis && !internal) return null;
  const context = [tenant.tenant_id, tenant.member_id, internal, props.analysis?.request].join("/");
  return (
    <section
      data-testid="brief"
      className="min-w-0 rounded-xl border border-hair border-l-4 border-l-accent bg-bg p-4 text-[14px] [overflow-wrap:anywhere]"
    >
      <div className="flex items-center justify-between gap-3">
        <div>
          <h3 className="m-0 text-[16px] font-bold">{props.analysis ? t("lavoro.br.analysis") : t("lavoro.br.entry")}</h3>
          <p className="mt-1 mb-0 text-muted">{props.analysis ? t("lavoro.br.introA") : t("lavoro.br.intro")}</p>
        </div>
        <button className="btn touch-44" type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
          {open ? t("lavoro.br.close") : t("lavoro.br.open")}
        </button>
      </div>
      {open && (
        <Suspense fallback={<p role="status">{t("lavoro.br.busy")}</p>}>
          <Panel key={context} {...props} tenant={tenant.tenant_id} internal={internal} done={() => setOpen(false)} />
        </Suspense>
      )}
    </section>
  );
}
