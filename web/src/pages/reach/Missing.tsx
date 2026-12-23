// «Da completare»: le installazioni di cui non si sa da dove si raggiungono o dove girano, a gruppi, con la risposta
// già proposta quando Regia la può dedurre. Si conferma un gruppo alla volta.
import { useCallback, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { environmentName, type ExposureBlock } from "../../components/environments";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { LongList } from "../posture/LongList";
import { reachApi, type Group, type Platform, type Source, type Undescribed } from "../../api/reachApi";
import { usePlatforms, useReload } from "./data";
import { PlatformDialog } from "./PlatformDialog";
import { SheetDialog } from "./SheetDialog";
import { EXPOSURES, Intro, Labelled, reachText } from "./parts";

const NEW = "new";

export function Missing() {
  const t = useT();
  const [all, setAll] = useState(false);
  const [saved, setSaved] = useState(0);
  const [sheet, setSheet] = useState(false);
  const closeSheet = useCallback(() => setSheet(false), []);
  const q = useQuery({ queryKey: ["reach", "missing", all], queryFn: () => reachApi.missing(all) });
  const platforms = usePlatforms();
  const m = q.data;
  const left = m ? m.groups.reduce((n, g) => n + g.items.length, 0) : 0;
  return (
    <div className="flex min-w-0 flex-col gap-5" data-testid="reach-missing">
      <Intro
        text={t("reach.c.intro")}
        action={
          m?.can_manage && (
            <button type="button" className="btn" onClick={() => setSheet(true)}>
              {t("reach.f.open")}
            </button>
          )
        }
      />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={4} />}
      {m && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <strong>
            {m.total === 0
              ? t("reach.c.empty")
              : left
                ? t("reach.c.left", { count: left, total: m.total })
                : t("reach.c.done")}
          </strong>
          <label className="flex min-h-[36px] items-center gap-2">
            <input type="checkbox" className="size-4" checked={all} onChange={(e) => setAll(e.target.checked)} />
            {t("reach.c.all")}
          </label>
        </div>
      )}
      <p role="status" className="m-0 font-semibold text-ok empty:hidden">
        {saved > 0 && t("reach.c.saved", { count: saved })}
      </p>
      {m && !m.can_manage && left > 0 && <p className="m-0 text-muted">{t("reach.c.noRole")}</p>}
      <ul className="m-0 flex list-none flex-col gap-4 p-0">
        {m?.groups.map((g, n) => (
          <GroupCard
            key={JSON.stringify([g.network, g.hosting, g.exposure, g.platform_id, g.no_exposure, g.no_platform])}
            g={g}
            first={n === 0}
            platforms={platforms.data?.items ?? []}
            canManage={m.can_manage}
            canAdd={!!platforms.data?.can_manage}
            onSaved={setSaved}
          />
        ))}
      </ul>
      {m && m.odd.length > 0 && <Odd items={m.odd} />}
      {sheet && <SheetDialog onSaved={setSaved} onClose={closeSheet} />}
    </div>
  );
}

/** Una riga per applicazione e motivo, anche se riguarda più servizi. */
function Odd({ items }: { items: Undescribed[] }) {
  const t = useT();
  const rows = [...new Map(items.map((i) => [`${i.application_key || i.id} ${i.odd}`, i])).values()];
  return (
    <details open={rows.length <= 3} className="border-l-2 border-flag pl-3" data-testid="reach-odd">
      <summary className="cursor-pointer font-semibold">{t("reach.c.odd", { count: rows.length })}</summary>
      <div className="pt-2">
        <LongList
          items={rows}
          name={(i) => i.application || i.service}
          render={(i) => (
            <li key={`${i.id} ${i.odd}`} className="py-1.5">
              <strong>{i.application || i.service}</strong>: {i.odd && t(`reach.c.odd.${i.odd}`)}{" "}
              {i.application_key && (
                <Link
                  to="/e/$key"
                  params={{ key: i.application_key }}
                  search={{ tab: "production" }}
                  className="text-accent underline"
                >
                  {t("reach.c.fix")}
                </Link>
              )}
            </li>
          )}
        />
      </div>
    </details>
  );
}

function From({ source }: { source: Source }) {
  const t = useT();
  if (!source) return null;
  return (
    <span className={`text-[12.5px] ${source === "public" ? "text-flag" : "text-muted"}`}>
      {t(`reach.c.from.${source}`)}
    </span>
  );
}

function groupTitle(g: Group, t: ReturnType<typeof useT>): string {
  if (g.network) return t("reach.c.network", { name: g.network });
  if (g.hosting) return t("reach.c.hosting", { name: g.hosting });
  return t(g.exposure_from === "private" ? "reach.c.inside" : "reach.c.other");
}

function GroupCard({
  g,
  first,
  platforms,
  canManage,
  canAdd,
  onSaved,
}: {
  g: Group;
  first: boolean;
  platforms: Platform[];
  canManage: boolean;
  canAdd: boolean;
  onSaved: (n: number) => void;
}) {
  const t = useT();
  const reload = useReload();
  // Una proposta da controllare non parte già scelta: si conferma solo ciò che si è guardato.
  const [exposure, setExposure] = useState<ExposureBlock>(g.sure || g.exposure_from !== "public" ? g.exposure : "");
  const [platform, setPlatform] = useState(g.platform_id);
  const [left, setLeft] = useState<Set<string>>(new Set());
  const [adding, setAdding] = useState(false);
  const ids = g.items.map((i) => i.id).filter((id) => !left.has(id));
  const save = useMutation({
    mutationFn: () => reachApi.describe(ids, g.no_exposure ? exposure : "", g.no_platform ? platform : ""),
    onSuccess: (r) => {
      onSaved(r.count);
      reload();
    },
  });
  const ready = ids.length > 0 && ((g.no_exposure && !!exposure) || (g.no_platform && !!platform));
  const toggle = (id: string) =>
    setLeft((s) => {
      const next = new Set(s);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  return (
    <li className="flex flex-col gap-3 border border-hair p-4" data-testid="reach-group">
      <div className="flex flex-wrap items-baseline gap-x-3">
        <h2 className="m-0 text-[16px] font-semibold [overflow-wrap:anywhere]">{groupTitle(g, t)}</h2>
        <span className="text-muted">{t("reach.c.count", { count: g.items.length })}</span>
      </div>
      <Items items={g.items} left={left} onToggle={canManage && g.items.length > 1 ? toggle : undefined} />
      {canManage && (
        <div className="flex flex-wrap items-start gap-4">
          {g.no_exposure && (
            <div className="flex min-w-0 flex-1 basis-60 flex-col gap-1">
              <Labelled label={t("reach.c.who")}>
                <Select
                  className="field"
                  value={exposure}
                  onChange={(e) => setExposure(e.target.value as ExposureBlock)}
                >
                  <option value="">{t("reach.c.pick")}</option>
                  {EXPOSURES.map((e) => (
                    <option key={e} value={e}>
                      {reachText(e)}
                    </option>
                  ))}
                </Select>
              </Labelled>
              <From source={g.exposure_from} />
            </div>
          )}
          {g.no_platform && (
            <div className="flex min-w-0 flex-1 basis-60 flex-col gap-1">
              <Labelled label={t("reach.c.where")}>
                <Select
                  className="field"
                  value={platform}
                  onChange={(e) => (e.target.value === NEW ? setAdding(true) : setPlatform(e.target.value))}
                >
                  <option value="">{t("reach.c.pick")}</option>
                  {platforms.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                  {canAdd && <option value={NEW}>{t("reach.c.newPlatform")}</option>}
                </Select>
              </Labelled>
              <From source={g.platform_from} />
            </div>
          )}
          <button
            type="button"
            className={`btn md:mt-[22px] ${ready && first ? "btn-primary" : ""}`}
            disabled={!ready || save.isPending}
            onClick={() => save.mutate()}
          >
            {t(left.size ? "reach.c.confirmSome" : "reach.c.confirm", { count: ids.length })}
          </button>
        </div>
      )}
      <ErrorNote error={save.error} />
      {adding && <PlatformDialog onSaved={setPlatform} onClose={() => setAdding(false)} />}
    </li>
  );
}

function Items({
  items,
  left,
  onToggle,
}: {
  items: Undescribed[];
  left: Set<string>;
  onToggle?: (id: string) => void;
}) {
  const t = useT();
  const line = (i: Undescribed) => (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {i.application || i.service}
      {i.application && i.service !== i.application && <span className="text-muted"> · {i.service}</span>}
      <span className="text-muted"> · {environmentName(i.environment)}</span>
      {i.url && <span className="text-muted"> · {i.url}</span>}
    </span>
  );
  if (items.length === 1) return line(items[0]);
  return (
    <details>
      <summary className="cursor-pointer text-accent">{t("reach.c.see")}</summary>
      <ul className="m-0 flex max-h-72 list-none flex-col gap-1 overflow-y-auto p-0 pt-2">
        {items.map((i) => (
          <li key={i.id}>
            {onToggle ? (
              <label className="flex items-baseline gap-2">
                <input type="checkbox" checked={!left.has(i.id)} onChange={() => onToggle(i.id)} />
                {line(i)}
              </label>
            ) : (
              line(i)
            )}
          </li>
        ))}
      </ul>
    </details>
  );
}
