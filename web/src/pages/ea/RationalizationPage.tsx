import { useFilteredPages } from "../../components/Pages";
// Ciclo di vita e razionalizzazione: valutazione TIME,
// capability con più applicazioni, fine supporto vicina, applicazioni senza capability,
// tecnologie con le date di fine supporto e fine vita, impostazioni del tenant.
import { Select } from "../../components/select";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { CatalogId } from "./catalogId";
import { Criticality, ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { TIME, canWriteEA, eaApi, type RatApp, type Settings, type Technology, type TimeRating } from "../../api/eaApi";
import { EaPage } from "./tabs";
import { Starter } from "./Starter";
import { SettingsPointer } from "./SettingsPointer";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { ConfirmStep } from "../../components/ConfirmStep";

const TIME_HELP = {
  get tolerate() {
    return tr("ea.rationalization.helpTolerate");
  },
  get invest() {
    return tr("ea.rationalization.helpInvest");
  },
  get migrate() {
    return tr("ea.rationalization.helpMigrate");
  },
  get eliminate() {
    return tr("ea.rationalization.helpEliminate");
  },
} as Record<TimeRating, string>;
const TIME_CLASS: Record<TimeRating, string> = {
  invest: "border-ok",
  tolerate: "border-accent",
  migrate: "border-flag",
  eliminate: "border-danger",
};

function AppName({ a }: { a: RatApp }) {
  return (
    <Link to="/e/$key" params={{ key: a.key }} className="font-medium text-fg no-underline hover:underline">
      {a.name}
      <span className="ml-1.5 text-[11px] text-muted">
        <CatalogId code={a.code} itemKey={a.key} />
      </span>
    </Link>
  );
}

function days(n: number) {
  if (n < 0)
    return <span className="font-semibold text-danger">{tr("ea.rationalization.expiredAgo", { count: -n })}</span>;
  if (n === 0) return <span className="font-semibold text-danger">{tr("ea.rationalization.today")}</span>;
  return (
    <span className={n <= 90 ? "font-semibold text-flag" : ""}>{tr("ea.rationalization.inDays", { count: n })}</span>
  );
}

export function RationalizationPage() {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  const r = useQuery({ queryKey: ["ea", "rationalization"], queryFn: eaApi.rationalization });
  const d = r.data;
  const repeated = useFilteredPages(
    d?.duplicates ?? [],
    (x) => [x.capability_name, x.capability_key, ...x.applications.flatMap((a) => [a.name, a.code])],
    15,
  );
  const orphans = useFilteredPages(d?.orphans ?? [], (a) => [a.name, a.key, a.code]);
  const techs = useQuery({ queryKey: ["ea", "technologies"], queryFn: eaApi.technologies });
  return (
    <EaPage active="rationalization" title={t("ea.rationalization.title")}>
      <p className="m-0 max-w-3xl text-muted">{t("ea.ratNotice")}</p>
      <ErrorNote error={r.error} />
      {d && (
        <>
          <div className="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-5">
            {(Object.keys(TIME) as TimeRating[]).map((k) => (
              <div key={k} className={`flex flex-col border-l-4 ${TIME_CLASS[k]} pl-3`}>
                <span className="label">{TIME[k]}</span>
                <span className="font-mono text-[28px] leading-none font-bold tabular">{d.time_counts[k]}</span>
                <span className="text-[12px] text-muted">{TIME_HELP[k]}</span>
              </div>
            ))}
            <div className="flex flex-col border-l-4 border-hair pl-3">
              <span className="label">{t("ea.rationalization.notRated")}</span>
              <span className="font-mono text-[28px] leading-none font-bold tabular">{d.time_counts.none}</span>
              <span className="text-[12px] text-muted">{t("ea.rationalization.noTime")}</span>
              {d.time_counts.none > 0 && (
                <span className="text-[12px] text-muted">{t("ea.order.rat.doveSiValuta")}</span>
              )}
            </div>
          </div>
          <Unrated apps={d.applications.filter((a) => !a.time)} canWrite={canWrite} />

          <section className="flex flex-col gap-2">
            <SectionTitle
              aside={
                <span className="text-[12px] text-muted">
                  {t("ea.rationalization.threshold", { count: d.settings.duplicate_min })}
                </span>
              }
            >
              {t("ea.rationalization.multiApps")}
            </SectionTitle>
            {d.duplicates.length === 0 && <p className="m-0 text-muted">{t("ea.rationalization.noMultiApps")}</p>}
            {repeated.controls}
            {repeated.items.map((x) => (
              <div key={x.capability_id} className="flex flex-col gap-1 border-b border-hair py-2">
                <span>
                  <Link to="/architecture/capability" className="font-semibold text-fg no-underline hover:underline">
                    {x.capability_name}
                  </Link>
                  <span className="ml-2 text-[12px] text-muted">{x.path.slice(0, -1).join(" / ")}</span>
                </span>
                <span className="flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                  {x.applications.map((a) => (
                    <span key={a.id} className="flex items-baseline gap-1.5">
                      <AppName a={a} />
                      <span className="text-muted">{a.time ? TIME[a.time] : t("ea.rationalization.timeToRate")}</span>
                    </span>
                  ))}
                </span>
              </div>
            ))}
          </section>

          <section className="flex flex-col gap-2">
            <SectionTitle
              aside={
                <span className="text-[12px] text-muted">
                  {t("ea.rationalization.notice", { count: d.settings.eol_warning_days })}
                </span>
              }
            >
              {t("ea.rationalization.endOfSupportNear")}
            </SectionTitle>
            {d.end_of_support.length === 0 && techs.data && techs.data.items.length === 0 && (
              <Starter
                title={t("ea.order.rat.tecEmptyTitle")}
                what={t("ea.order.rat.tecEmptyWhat")}
                unlocks={t("ea.order.rat.tecEmptyUnlock")}
                canWrite={canWrite}
                extra={
                  <Link to="/architecture/settings" className="btn btn-primary no-underline">
                    {t("ea.order.rat.tecAdd")}
                  </Link>
                }
              />
            )}
            {d.end_of_support.length === 0 && !(techs.data && techs.data.items.length === 0) && (
              <p className="m-0 text-muted">{t("ea.rationalization.noExpiring")}</p>
            )}
            {d.end_of_support.length > 0 && (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[620px] border-collapse text-[12.5px]">
                  <thead>
                    <tr className="label h-9 text-left">
                      <th scope="col" className="border-b-2 border-rule pr-3">
                        {t("ea.rationalization.application")}
                      </th>
                      <th scope="col" className="border-b-2 border-rule px-3">
                        {t("ea.rationalization.technology")}
                      </th>
                      <th scope="col" className="border-b-2 border-rule px-3">
                        {t("ea.rationalization.endOfSupport")}
                      </th>
                      <th scope="col" className="border-b-2 border-rule px-3">
                        {t("ea.rationalization.endOfLife")}
                      </th>
                      <th scope="col" className="border-b-2 border-rule pl-3">
                        {t("ea.rationalization.expiry")}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {d.end_of_support.map((x) => (
                      <tr key={`${x.application.id}-${x.technology_id}`} className="border-b border-hair">
                        <td className="py-1.5 pr-3">
                          <AppName a={x.application} />
                        </td>
                        <td className="px-3 py-1.5">{x.technology}</td>
                        <td className="px-3 py-1.5 font-mono">{x.end_of_support ? date(x.end_of_support) : "—"}</td>
                        <td className="px-3 py-1.5 font-mono">{x.end_of_life ? date(x.end_of_life) : "—"}</td>
                        <td className="py-1.5 pl-3">{days(x.days_left)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <div className="grid gap-8 lg:grid-cols-2">
            <section className="flex flex-col gap-2">
              <SectionTitle>{t("ea.rationalization.retiring")}</SectionTitle>
              {d.retiring_with_dependents.length === 0 && (
                <p className="m-0 text-muted">{t("ea.rationalization.none")}</p>
              )}
              {d.retiring_with_dependents.map((a) => (
                <p key={a.id} className="m-0 flex items-baseline gap-2 border-b border-hair py-1.5 text-[12.5px]">
                  <span className="min-w-0 flex-1">
                    <AppName a={a} />
                  </span>
                  <span className="text-muted">{a.time ? TIME[a.time] : ""}</span>
                  <Link to="/architecture/map" search={{ node: a.key }} className="text-accent underline">
                    {t("ea.rationalization.dependents", { count: a.dependents })}
                  </Link>
                </p>
              ))}
            </section>
            <section className="flex flex-col gap-2">
              <SectionTitle>{t("ea.rationalization.orphans")}</SectionTitle>
              {d.orphans.length === 0 && <p className="m-0 text-muted">{t("ea.rationalization.noOrphans")}</p>}
              {orphans.controls}
              <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
                {orphans.items.map((a) => (
                  <AppName key={a.id} a={a} />
                ))}
              </p>
            </section>
          </div>

          <TimeTable apps={d.applications} canWrite={canWrite} />
          {canWrite && <SettingsPointer k="ea.order.technologiesPointer" />}
        </>
      )}
    </EaPage>
  );
}

/** Le applicazioni senza valutazione TIME, con il rimando alla loro scheda e alla tabella più sotto. */
function Unrated({ apps, canWrite }: { apps: RatApp[]; canWrite: boolean }) {
  const t = useT();
  if (apps.length === 0) return null;
  const SHOWN = 30;
  return (
    <section
      className="flex max-w-3xl flex-col gap-1.5"
      aria-label={t("ea.order.rat.toAssess", { count: apps.length })}
      data-testid="non-valutate"
    >
      <SectionTitle>{t("ea.order.rat.toAssess", { count: apps.length })}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {t("ea.order.rat.comeSiValuta")}
        {canWrite && (
          <>
            {" "}
            <button
              type="button"
              className="text-accent underline"
              onClick={() =>
                document.getElementById("valutazione-time")?.scrollIntoView({ behavior: "smooth", block: "start" })
              }
            >
              {t("ea.order.rat.vaiTabella")}
            </button>
          </>
        )}
      </p>
      <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
        {apps.slice(0, SHOWN).map((a) => (
          <AppName key={a.id} a={a} />
        ))}
        {apps.length > SHOWN && (
          <span className="text-muted">{t("ea.order.rat.andOthers", { count: apps.length - SHOWN })}</span>
        )}
      </p>
    </section>
  );
}

function TimeTable({ apps, canWrite }: { apps: RatApp[]; canWrite: boolean }) {
  const t = useT();
  const [filter, setFilter] = useState("");
  const shown = apps.filter((a) => !filter || (filter === "none" ? !a.time : a.time === filter));
  const slice = useFilteredPages(shown, (a) => [a.name, a.key, a.code, a.team]);
  return (
    <section className="flex flex-col gap-2" id="valutazione-time">
      {slice.controls}
      <SectionTitle
        aside={
          <Select
            aria-label={t("ea.rationalization.filterByRating")}
            className="field w-auto py-0.5 text-[12px]"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          >
            <option value="">{t("ea.rationalization.all")}</option>
            {Object.entries(TIME).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
            <option value="none">{t("ea.rationalization.notRated")}</option>
          </Select>
        }
      >
        {t("ea.rationalization.timeRating")}
      </SectionTitle>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] border-collapse text-[12.5px]">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {t("ea.rationalization.application")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.rationalization.team")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.rationalization.criticality")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {t("ea.rationalization.dependentsCol")}
              </th>
              {/* i18n-ok: sigla */}
              <th scope="col" className="border-b-2 border-rule px-3">
                TIME
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3">
                {t("ea.rationalization.rationale")}
              </th>
            </tr>
          </thead>
          <tbody>
            {shown.length === 0 && (
              <tr>
                <td colSpan={6} className="py-3 text-muted">
                  {t("scale.empty")}
                </td>
              </tr>
            )}
            {slice.items.map((a) => (
              <TimeRow key={a.id} app={a} canWrite={canWrite} />
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function TimeRow({ app, canWrite }: { app: RatApp; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [note, setNote] = useState(app.time_note);
  const save = useMutation({
    mutationFn: (v: { rating: string; note: string }) => eaApi.setTime(app.id, v.rating, v.note),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ea"] }),
  });
  return (
    <tr className="border-b border-hair">
      <td className="py-1.5 pr-3">
        <AppName a={app} />
      </td>
      <td className="px-3 py-1.5">{app.team ?? "—"}</td>
      <td className="px-3 py-1.5">
        <Criticality value={app.criticality} critical={app.dora} />
      </td>
      <td className="px-3 py-1.5 text-right font-mono">{app.dependents}</td>
      <td className="px-3 py-1">
        {canWrite ? (
          <Select
            aria-label={t("ea.rationalization.ratingOf", { name: app.name })}
            className="field w-32 py-1"
            value={app.time ?? ""}
            disabled={save.isPending}
            onChange={(e) => save.mutate({ rating: e.target.value, note })}
          >
            <option value="">—</option>
            {Object.entries(TIME).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        ) : app.time ? (
          TIME[app.time]
        ) : (
          "—"
        )}
      </td>
      <td className="py-1 pl-3">
        {canWrite ? (
          <input
            aria-label={t("ea.rationalization.rationaleOf", { name: app.name })}
            className="field py-1"
            value={note}
            onChange={(e) => setNote(e.target.value)}
            onBlur={() => note !== app.time_note && save.mutate({ rating: app.time ?? "", note })}
          />
        ) : (
          app.time_note || "—"
        )}
        {save.error && <ErrorNote error={save.error} />}
      </td>
    </tr>
  );
}

export function Technologies({ canWrite }: { canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const techs = useQuery({ queryKey: ["ea", "technologies"], queryFn: eaApi.technologies });
  const empty = { name: "", version: "", vendor: "", category: "", end_of_support: "", end_of_life: "" };
  const [f, setF] = useState(empty);
  const [editing, setEditing] = useState<string | null>(null);
  const done = () => qc.invalidateQueries({ queryKey: ["ea"] });
  const save = useSingleSubmission({
    mutationFn: () => (editing ? eaApi.updateTechnology(editing, f) : eaApi.createTechnology(f)),
    onSuccess: () => {
      setF(empty);
      setEditing(null);
      done();
    },
  });
  const remove = useMutation({ mutationFn: (id: string) => eaApi.deleteTechnology(id), onSuccess: done });
  const edit = (x: Technology) => {
    setEditing(x.id);
    setF({
      name: x.name,
      version: x.version,
      vendor: x.vendor,
      category: x.category,
      end_of_support: x.end_of_support?.slice(0, 10) ?? "",
      end_of_life: x.end_of_life?.slice(0, 10) ?? "",
    });
  };
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("ea.rationalization.technologies")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("ea.rationalization.techIntro")}</p>
      {canWrite && (
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <label className="flex min-w-0 flex-[1_1_160px] flex-col gap-1">
            <span className="label">
              {editing ? t("ea.rationalization.editTech") : t("ea.rationalization.newTech")}
            </span>
            <input
              className="field"
              required
              value={f.name}
              onChange={(e) => setF({ ...f, name: e.target.value })}
              placeholder={t("ea.rationalization.techPlaceholder")}
            />
          </label>
          <label className="flex w-24 flex-col gap-1">
            <span className="label">{t("ea.rationalization.version")}</span>
            <input className="field" value={f.version} onChange={(e) => setF({ ...f, version: e.target.value })} />
          </label>
          <label className="flex w-32 flex-col gap-1">
            <span className="label">{t("ea.rationalization.vendor")}</span>
            <input className="field" value={f.vendor} onChange={(e) => setF({ ...f, vendor: e.target.value })} />
          </label>
          <label className="flex w-32 flex-col gap-1">
            <span className="label">{t("ea.rationalization.category")}</span>
            <input
              className="field"
              list="ea-tech-cat"
              value={f.category}
              onChange={(e) => setF({ ...f, category: e.target.value })}
            />
            <datalist id="ea-tech-cat">
              {(["language", "framework", "database", "middleware", "os", "product"] as const).map((c) => (
                <option key={c} value={t(`ea.rationalization.cat.${c}`)} />
              ))}
            </datalist>
          </label>
          <label className="flex w-40 flex-col gap-1">
            <span className="label">{t("ea.rationalization.endOfSupport")}</span>
            <input
              className="field"
              type="date"
              value={f.end_of_support}
              onChange={(e) => setF({ ...f, end_of_support: e.target.value })}
            />
          </label>
          <label className="flex w-40 flex-col gap-1">
            <span className="label">{t("ea.rationalization.endOfLife")}</span>
            <input
              className="field"
              type="date"
              value={f.end_of_life}
              onChange={(e) => setF({ ...f, end_of_life: e.target.value })}
            />
          </label>
          <button className="btn btn-primary" disabled={save.isPending}>
            {editing ? t("ea.rationalization.save") : t("ea.rationalization.add")}
          </button>
          {editing && (
            <button
              type="button"
              className="btn"
              onClick={() => {
                setEditing(null);
                setF(empty);
              }}
            >
              {t("ea.rationalization.cancel")}
            </button>
          )}
          <div className="basis-full">
            <ErrorNote error={save.error ?? remove.error} />
          </div>
        </form>
      )}
      <div className="overflow-x-auto">
        <table className="w-full min-w-[640px] border-collapse text-[12.5px]">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {t("ea.rationalization.technology")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.rationalization.category")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.rationalization.endOfSupport")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.rationalization.endOfLife")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {t("ea.rationalization.applications")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3" />
            </tr>
          </thead>
          <tbody>
            {techs.data?.items.map((x) => (
              <tr key={x.id} className="border-b border-hair">
                <td className="py-1.5 pr-3">
                  <span className="font-medium">{x.name}</span> {x.version}{" "}
                  {x.vendor && <span className="text-muted">· {x.vendor}</span>}
                </td>
                <td className="px-3 py-1.5">{x.category || "—"}</td>
                <td className="px-3 py-1.5 font-mono">{x.end_of_support ? date(x.end_of_support) : "—"}</td>
                <td className="px-3 py-1.5 font-mono">{x.end_of_life ? date(x.end_of_life) : "—"}</td>
                <td className="px-3 py-1.5 text-right font-mono">{x.applications}</td>
                <td className="py-1.5 pl-3 text-right whitespace-nowrap">
                  {x.days_left !== null && x.days_left <= 180 && <span className="mr-3">{days(x.days_left)}</span>}
                  {canWrite && (
                    <div className="inline-flex flex-wrap justify-end gap-3 text-[12px]">
                      <button className="text-accent underline" onClick={() => edit(x)}>
                        {t("ea.rationalization.edit")}
                      </button>
                      <ConfirmStep
                        link
                        danger
                        className="whitespace-normal text-left"
                        label={t("ea.rationalization.delete")}
                        question={t("ea.rationalization.deleteQuestion", { name: `${x.name} ${x.version}`.trim() })}
                        confirmLabel={t("ea.rationalization.deleteConfirm")}
                        effects={
                          x.applications > 0 ? [t("ea.rationalization.deleteApps", { count: x.applications })] : []
                        }
                        disabled={remove.isPending}
                        onConfirm={() => remove.mutate(x.id)}
                      />
                    </div>
                  )}
                </td>
              </tr>
            ))}
            {techs.data?.items.length === 0 && (
              <tr>
                <td colSpan={6} className="py-6 text-muted">
                  {t("ea.rationalization.noTechnologies")}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}

export function SettingsForm({ settings }: { settings: Settings }) {
  const t = useT();
  const qc = useQueryClient();
  const [f, setF] = useState({
    node_types: settings.node_types.join(", "),
    eol: settings.eol_warning_days,
    dup: settings.duplicate_min,
  });
  const save = useMutation({
    mutationFn: () =>
      eaApi.updateSettings({
        node_types: f.node_types
          .split(/[,\s]+/)
          .map((s) => s.trim())
          .filter(Boolean),
        eol_warning_days: Number(f.eol),
        duplicate_min: Number(f.dup),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ea"] }),
  });
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("ea.rationalization.settings")}</SectionTitle>
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="flex min-w-0 flex-[1_1_320px] flex-col gap-1">
          <span className="label">{t("ea.rationalization.nodeTypes")}</span>
          <input
            className="field font-mono"
            value={f.node_types}
            onChange={(e) => setF({ ...f, node_types: e.target.value })}
          />
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{t("ea.rationalization.noticeDays")}</span>
          <input
            className="field"
            type="number"
            min={0}
            max={3650}
            value={f.eol}
            onChange={(e) => setF({ ...f, eol: Number(e.target.value) })}
          />
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{t("ea.rationalization.duplicatesFrom")}</span>
          <input
            className="field"
            type="number"
            min={2}
            max={50}
            value={f.dup}
            onChange={(e) => setF({ ...f, dup: Number(e.target.value) })}
          />
        </label>
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("ea.rationalization.save")}
        </button>
        <div className="basis-full">
          <ErrorNote error={save.error} />
          {save.isSuccess && <p className="m-0 text-[12.5px] text-ok">{t("ea.rationalization.settingsSaved")}</p>}
        </div>
      </form>
    </section>
  );
}
