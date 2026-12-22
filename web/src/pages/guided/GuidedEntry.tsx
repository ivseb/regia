import { lazy, Suspense, useState } from "react";
import { createPortal } from "react-dom";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { call } from "../../api";
import { moduleOn } from "../../modules";
import { writesWholeOrg } from "../../lib/orgReach";
import { ErrorNote } from "../../components/ui";

const Desk = lazy(() => import("./GuidedDesk"));
export type GuideIndex = {
  enabled: boolean;
  items: { id: string; title: string; stage: string; owner: string; at: string; published: boolean; source?: string }[];
};
function useIndex() {
  const { data: me } = useMe();
  const active = me?.active_tenant;
  // Come per il server (guidedEnabled): portale o modifica sull'organizzazione, non solo su un'unità.
  const enabled =
    moduleOn(me, "demand") &&
    (!!active?.permissions.some((p) => ["*", "portal.submit"].includes(p)) || writesWholeOrg(me));
  return useQuery({
    queryKey: ["guided", active?.tenant_id, active?.member_id],
    enabled,
    queryFn: () => call<GuideIndex>("GET", "/demand/guides"),
    staleTime: 15000,
    retry: false,
  });
}

export function GuidedConfig() {
  const t = useT(),
    qc = useQueryClient();
  const index = useIndex();
  const tenant = useMe().data?.active_tenant?.tenant_id;
  const set = useMutation({
    mutationFn: (enabled: boolean) => call("PUT", "/tenant/guided-drafts", { tenant, enabled }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["guided"] }),
  });
  if (!index.data) return <ErrorNote error={index.error} />;
  return (
    <section data-testid="guided-config" className="flex flex-col items-start gap-2 border-l-2 border-accent pl-3">
      <strong>{t("ideaGuide.config")}</strong>
      <p className="m-0 text-[13px] text-muted">{t("ideaGuide.configHelp")}</p>
      {index.data.enabled && (
        <span className="text-ok" role="status">
          {t("ideaGuide.enabled")}
        </span>
      )}
      <button className="btn" type="button" disabled={set.isPending} onClick={() => set.mutate(!index.data!.enabled)}>
        {t(index.data.enabled ? "ideaGuide.off" : "ideaGuide.on")}
      </button>
      <ErrorNote error={set.error} />
    </section>
  );
}

export function GuidedEntry({
  compact = false,
  source,
  portalEntry,
}: {
  compact?: boolean;
  source?: string;
  portalEntry?: string;
}) {
  const t = useT();
  const index = useIndex();
  const [shown, open] = useState(false);
  if (!index.data?.enabled || index.isError) return null;
  const n = index.data.items.filter((i) => !i.published).length;
  return (
    <>
      {compact || source ? (
        <button type="button" className="btn" data-testid="guide-open" onClick={() => open(true)}>
          {t(source ? "ideaGuide.openDemand" : "ideaGuide.name")}
          {!source && n > 0 && <span className="ml-1 font-mono">{n}</span>}
        </button>
      ) : (
        <section
          className="mb-3 flex min-w-0 flex-wrap items-center gap-3 rounded-xl border border-accent bg-sel p-4 text-[14px]"
          data-testid="guided-entry"
        >
          <div className="min-w-0 flex-1 basis-64">
            <h3 className="m-0 flex flex-wrap items-center gap-2 text-[17px] font-bold">
              {t("ideaGuide.name")}{" "}
              <span className="rounded border border-accent px-1.5 text-[11px] text-accent">
                {t("ideaGuide.pilot")}
              </span>
            </h3>
            <p className="mt-1 mb-0 max-w-prose text-muted">{t("ideaGuide.enter")}</p>
          </div>
          <button type="button" className="btn btn-primary" data-testid="guide-open" onClick={() => open(true)}>
            {t("ideaGuide.entry")} <span aria-hidden="true">→</span>
          </button>
        </section>
      )}
      {shown &&
        createPortal(
          <Suspense
            fallback={
              <div role="status" className="fixed bottom-6 left-6 z-50 bg-bg p-3">
                {t("ideaGuide.wait")}
              </div>
            }
          >
            <Desk index={index.data} portalEntry={portalEntry} source={source} close={() => open(false)} />
          </Suspense>,
          document.body,
        )}
    </>
  );
}
