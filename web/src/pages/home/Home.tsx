// La pagina iniziale (/home): una vista già pronta per ogni attività della persona e, con più attività, un riepilogo
// davanti. «Personalizza» lavora su una copia: finché non si salva, la pagina resta com'era.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { homeApi, type Home as HomeData, type ViewKey } from "../../api/homeApi";
import { TabRail } from "../../components/TabRail";
import { ErrorNote, Loading, useExitWarning } from "../../components/ui";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { addView, isCustom, OVERVIEW, removeView, setTiles, tabsOf, tilesOf, type TabKey } from "../../lib/home";
import { PageHeader, useMe } from "../../shell";
import { useSavedCharts } from "../charts/data";
import { AddPanel, ViewButtons } from "./AddPanel";
import { TileGrid } from "./TileGrid";
import { Waiting } from "./Waiting";

export function Home({ view, onView }: { view?: TabKey; onView: (v: TabKey) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const q = useQuery({ queryKey: ["home"], queryFn: homeApi.get });
  const charts = useSavedCharts();
  const [draft, setDraft] = useState<HomeData>();
  const free = useExitWarning(!!draft && draft !== q.data);
  const save = useMutation({
    mutationFn: homeApi.save,
    onSuccess: (h) => {
      qc.setQueryData(["home"], h);
      setDraft(undefined);
    },
  });
  const home = draft ?? q.data;
  if (!home)
    return (
      <>
        <Greeting />
        <div className="px-4 md:px-7">{q.error ? <ErrorNote error={q.error} /> : <Loading rows={6} />}</div>
      </>
    );
  const tabs = tabsOf(home);
  const tab = tabs.find((k) => k === view) ?? tabs[0];
  const newChart = async () => {
    if (draft && draft !== q.data) await save.mutateAsync(draft);
    free();
    void navigate({ to: "/charts/new", search: { view: tab } });
  };
  const change = (h: HomeData, to?: TabKey) => {
    setDraft(h);
    if (to) onView(to);
  };
  const start = (v: ViewKey) => save.mutate(addView(home, v), { onSuccess: () => onView(v) });
  return (
    <>
      <Greeting
        actions={
          draft ? (
            <>
              {tab && isCustom(draft, tab) && (
                <button type="button" className="btn btn-quiet" onClick={() => change(setTiles(draft, tab, null))}>
                  {t("home.reset")}
                </button>
              )}
              <button type="button" className="btn" disabled={save.isPending} onClick={() => setDraft(undefined)}>
                {t("home.cancel")}
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={save.isPending}
                onClick={() => save.mutate(draft)}
              >
                {t("home.save")}
              </button>
            </>
          ) : (
            tab && (
              <>
                <Link to="/charts/new" search={{ view: tab }} className="btn no-underline">
                  {t("charts.create")}
                </Link>
                <button type="button" className="btn" onClick={() => setDraft(home)}>
                  {t("home.customize")}
                </button>
              </>
            )
          )
        }
      />
      {tabs.length > 1 && <Tabs tabs={tabs} tab={tab} onView={onView} />}
      <div className="flex min-w-0 flex-col gap-8 px-4 pt-4 pb-24 md:px-7">
        <ErrorNote error={save.error ?? charts.error} />
        {draft && tab && (
          <AddPanel
            key={tab}
            home={draft}
            tab={tab}
            tiles={tilesOf(draft, tab)}
            charts={charts.data ?? []}
            onTiles={(tiles) => change(setTiles(draft, tab, tiles))}
            onAddView={(v) => change(addView(draft, v), v)}
            onNewChart={() => void newChart()}
          />
        )}
        <Waiting />
        {!tab && home.available.length > 0 && (
          <section className="flex max-w-3xl flex-col items-start gap-3 border-t border-rule pt-4">
            <p className="m-0 text-[16px]">{t("home.noViews")}</p>
            <span className="flex flex-wrap gap-2">
              <ViewButtons keys={home.available} busy={save.isPending} onAdd={start} />
            </span>
          </section>
        )}
        {tab && <View home={home} tab={tab} charts={charts} onChange={draft && ((h) => change(h))} />}
        {draft && tab && tab !== OVERVIEW && (
          <button
            type="button"
            className="btn self-start"
            onClick={() => change(removeView(draft, tab), tabsOf(removeView(draft, tab))[0])}
          >
            {t("home.removeView", { name: t(`home.tab.${tab}`) })}
          </button>
        )}
      </div>
    </>
  );
}

type ViewProps = {
  home: HomeData;
  tab: TabKey;
  charts: ReturnType<typeof useSavedCharts>;
  onChange?: (h: HomeData) => void;
};

function View({ home, tab, charts, onChange }: ViewProps) {
  const t = useT();
  const tiles = tilesOf(home, tab);
  return (
    <>
      {tiles.length === 0 && !onChange && <p className="m-0 text-muted">{t("home.emptyView")}</p>}
      <TileGrid
        key={tab}
        home={home}
        tiles={tiles}
        charts={charts}
        onChange={onChange && ((next) => onChange(setTiles(home, tab, next)))}
      />
    </>
  );
}

function Greeting({ actions }: { actions?: React.ReactNode }) {
  const t = useT();
  const name = (useMe().data?.display_name ?? "").trim().split(/\s+/)[0];
  const [now] = useState(() => new Date());
  const part = now.getHours() < 13 ? "morning" : now.getHours() < 18 ? "afternoon" : "evening";
  return (
    <PageHeader
      path={fmtDate(now, { weekday: "long", day: "numeric", month: "long" })}
      title={t(`home.${part}`, { name })}
      actions={actions}
    />
  );
}

function Tabs({ tabs, tab, onView }: { tabs: TabKey[]; tab: TabKey; onView: (v: TabKey) => void }) {
  const t = useT();
  return (
    <div className="ux-tabs border-b border-hair px-4 md:px-7">
      <TabRail>
        <nav aria-label={t("home.tabs")} className="flex min-w-0 gap-6 overflow-x-auto">
          {tabs.map((k) => (
            <button
              key={k}
              type="button"
              aria-current={k === tab ? "page" : undefined}
              className={`touch-44 shrink-0 border-0 border-b-[3px] bg-transparent px-0 py-2.5 whitespace-nowrap ${
                k === tab ? "border-accent font-semibold" : "border-transparent text-muted hover:text-fg"
              }`}
              onClick={() => onView(k)}
            >
              {t(`home.tab.${k}`)}
            </button>
          ))}
        </nav>
      </TabRail>
    </div>
  );
}
