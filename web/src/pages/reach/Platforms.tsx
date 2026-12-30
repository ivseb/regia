// «Dove girano»: le piattaforme, con quante applicazioni ospita ognuna e quante sono aperte a Internet.
import { useCallback, useState } from "react";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { daysUntil } from "../../lib/posture";
import { giorno } from "../devsecops/parts";
import type { Platform } from "../../api/reachApi";
import { usePlatforms } from "./data";
import { PlatformApps } from "./PlatformApps";
import { PlatformDialog } from "./PlatformDialog";
import { Intro } from "./parts";

/** Il supporto che finisce si dice da sei mesi prima. */
const SOON = 180;

export function Platforms({ onRisks }: { onRisks: (platform: string) => void }) {
  const t = useT();
  const q = usePlatforms();
  const [open, setOpen] = useState<Platform | "new" | null>(null);
  const close = useCallback(() => setOpen(null), []);
  const d = q.data;
  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="reach-platforms">
      <Intro
        text={t("reach.pf.intro")}
        action={
          d?.can_manage && (
            <button type="button" className="btn btn-primary" onClick={() => setOpen("new")}>
              {t("reach.pf.add")}
            </button>
          )
        }
      />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={3} />}
      {d && d.items.length === 0 && (
        <p className="m-0 text-[16px]">{t(d.can_manage ? "reach.pf.none" : "reach.pf.noneYet")}</p>
      )}
      <ul className="m-0 list-none p-0">
        {d?.items.map((p) => (
          <li
            key={p.id}
            className="flex flex-col gap-2 border-b border-hair py-3 md:flex-row md:items-start md:gap-6"
            data-testid="reach-platform"
          >
            <PlatformText p={p} />
            <div className="flex shrink-0 flex-wrap gap-2">
              {p.applications > 0 && (
                <button type="button" className="btn" onClick={() => onRisks(p.name)}>
                  {t("reach.pf.see")}
                </button>
              )}
              {d.can_manage && (
                <button
                  type="button"
                  className="btn btn-quiet"
                  aria-label={t("reach.pf.edit", { name: p.name })}
                  onClick={() => setOpen(p)}
                >
                  {t("reach.pf.change")}
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {open && <PlatformDialog p={open === "new" ? undefined : open} onClose={close} />}
    </div>
  );
}

function PlatformText({ p }: { p: Platform }) {
  const t = useT();
  const left = daysUntil(p.end_of_support);
  const about = [
    t(`reach.pf.kind.${p.kind}`),
    p.provider && t(`reach.pf.provider.${p.provider}`),
    p.location,
    p.patched_by && t(`reach.pf.patchedBy.${p.patched_by}`),
    p.team,
  ].filter(Boolean);
  return (
    <div className="flex min-w-0 flex-1 flex-col gap-1">
      <span className="font-semibold">{p.name}</span>
      <span>
        {p.applications ? t("reach.pf.apps", { count: p.applications }) : t("reach.pf.noApps")}
        {p.open > 0 && `, ${t("reach.pf.open", { count: p.open })}`}
      </span>
      {p.end_of_support && left <= SOON && (
        <span className={left < 0 ? "font-semibold text-danger" : "text-flag"}>
          {t(left < 0 ? "reach.pf.ended" : "reach.pf.ends", { date: giorno(p.end_of_support) })}
        </span>
      )}
      <span className="text-[12.5px] text-muted">{about.join(" · ")}</span>
      {p.from_pipeline && <span className="text-[13px] text-flag">{t("reach.pf.fromPipeline")}</span>}
      {p.note && <span className="text-[13px] [overflow-wrap:anywhere]">{p.note}</span>}
      {p.applications > 0 && <PlatformApps p={p} />}
    </div>
  );
}
