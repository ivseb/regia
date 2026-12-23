// Come stanno i collegamenti: quattro gruppi, prima chi ha smesso, e per ogni applicazione che cosa manca e da quando.
import { useQuery } from "@tanstack/react-query";
import { connectionsApi, type ApplicationHealth, type Health, type Why } from "../../api/connectionsApi";
import { useFilteredPages } from "../../components/Pages";
import { ErrorNote, Loading } from "../../components/ui";
import { counts, GROUPS, opened, reasons, type Group, type LinksSearch } from "../../lib/connections";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";
import { UnmappedServices } from "../devsecops/UnmappedServices";

const TONE: Record<Group, string> = { stopped: "text-danger", part: "text-flag", never: "text-muted", all: "text-ok" };

const SHOWN = 3;

function whyText(t: ReturnType<typeof useT>, w: Why): string {
  if (w.code !== "stopped" && w.code !== "scans_stopped") return t(`connections.w.${w.code}`);
  const text = t(`connections.w.${w.code}`, { date: giorno(w.since) });
  return w.every > 0 ? `${text} ${t("connections.w.every", { count: w.every })}` : text;
}

/** Un motivo, con i servizi a cui vale quando l'applicazione ne ha più d'uno. */
function Reason({ why, services, named }: { why: Why; services: string[]; named: boolean }) {
  const t = useT();
  const more = services.length - SHOWN;
  return (
    <span className="[overflow-wrap:anywhere]">
      {whyText(t, why)}
      {named && (
        <span className="text-muted">
          {" "}
          {services.slice(0, SHOWN).join(", ")}
          {more > 0 && ` ${t("connections.w.more", { count: more })}`}
        </span>
      )}
    </span>
  );
}

function Row({ a, onConnect }: { a: ApplicationHealth; onConnect: () => void }) {
  const t = useT();
  const why = a.services.flatMap((s) => s.why);
  const blind = a.state !== "never" && a.services.some((s) => s.deploy_at && !s.located);
  return (
    <li
      className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2 border-b border-hair py-3"
      data-testid={`collegamento-${a.ref}`}
    >
      <div className="flex min-w-0 flex-1 basis-80 flex-col gap-0.5">
        <span>
          <strong className="[overflow-wrap:anywhere]">{a.title}</strong>
          {(a.lead || a.team) && <span className="text-muted"> · {a.lead || a.team}</span>}
        </span>
        {a.services.length === 0 && <span className="text-muted">{t("connections.w.never")}</span>}
        {reasons(why).map((r) => (
          <Reason key={r.why.service + r.why.code} {...r} named={a.services.length > 1} />
        ))}
        {why.length === 0 && a.last_at && (
          <span className="text-muted">{t("connections.last", { date: giorno(a.last_at) })}</span>
        )}
        {blind && <span className="text-muted">{t("connections.w.where")}</span>}
        {a.key_until && (
          <span className="text-[13px] text-muted">{t("connections.keyUntil", { date: giorno(a.key_until) })}</span>
        )}
      </div>
      {a.can_connect && (
        <button type="button" className="btn" onClick={onConnect}>
          {t(a.state === "never" ? "connections.go.connect" : "connections.go.open")}
        </button>
      )}
    </li>
  );
}

function List({ h, search, onSearch }: { h: Health; search: LinksSearch; onSearch: (s: LinksSearch) => void }) {
  const t = useT();
  const mine = h.applications.filter((a) => a.mine);
  const apps = search.mine ? mine : h.applications;
  const n = counts(apps);
  const group = opened(apps, search.state);
  const rows = apps.filter((a) => a.state === group);
  const pages = useFilteredPages(
    rows,
    (a) => [a.title, a.ref, a.team, a.lead],
    { size: 25, searchLabel: t("connections.search") },
    -1,
    group + String(!!search.mine),
  );
  const total = apps.length - n.supplier;
  return (
    <section className="flex min-w-0 flex-col gap-4" data-testid="salute-collegamenti">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="m-0 text-[17px]">
          {total === 0 ? t("connections.none") : t("connections.summary", { count: n.all, total })}
        </p>
        {h.applications.some((a) => a.can_connect) && (
          <button type="button" className="btn btn-primary" onClick={() => onSearch({ ...search, connect: true })}>
            {t("connections.connect")}
          </button>
        )}
      </div>
      <div role="group" aria-label={t("connections.groups")} className="grid grid-cols-2 gap-2 md:grid-cols-4">
        {GROUPS.map((g) => (
          <button
            key={g}
            type="button"
            aria-pressed={g === group}
            onClick={() => onSearch({ ...search, state: g })}
            className={`flex min-h-11 flex-col items-start gap-0.5 border px-3 py-2 text-left ${g === group ? "border-accent bg-sel" : "border-hair"}`}
          >
            <span className={`tabular text-2xl font-semibold ${n[g] ? TONE[g] : "text-muted"}`}>{n[g]}</span>
            <span>{t(`connections.g.${g}`, { count: n[g] })}</span>
          </button>
        ))}
      </div>
      {mine.length > 0 && mine.length < h.applications.length && (
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={!!search.mine}
            onChange={(e) => onSearch({ mine: e.target.checked || undefined })}
          />
          {t("connections.mine")}
        </label>
      )}
      <div>
        {pages.controls}
        {rows.length === 0 && total > 0 && <p className="m-0 text-muted">{t(`connections.empty.${group}`)}</p>}
        <ul className="m-0 list-none p-0">
          {pages.items.map((a) => (
            <Row key={a.id} a={a} onConnect={() => onSearch({ ...search, app: a.id })} />
          ))}
        </ul>
      </div>
      {n.supplier > 0 && <p className="m-0 text-muted">{t("connections.supplier", { count: n.supplier })}</p>}
    </section>
  );
}

export function ConnectionHealth({ search, onSearch }: { search: LinksSearch; onSearch: (s: LinksSearch) => void }) {
  const q = useQuery({ queryKey: ["connections"], queryFn: connectionsApi.health });
  if (q.isPending) return <Loading rows={6} />;
  if (q.error) return <ErrorNote error={q.error} />;
  return (
    <>
      <List h={q.data} search={search} onSearch={onSearch} />
      {q.data.unmapped > 0 && <UnmappedServices link={false} />}
    </>
  );
}
