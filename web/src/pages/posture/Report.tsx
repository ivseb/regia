// Il report: ciò che si stava guardando, con gli stessi filtri, da stampare in PDF o aprire come foglio di calcolo.
import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";
import { useMe } from "../../shell";
import { downloadText } from "../../configHub/csvModels";
import { giorno } from "../devsecops/parts";
import { sentences } from "./sentences";
import { Trend } from "./Trend";
import { csv, type AreaRow, type Posture, type PostureSearch } from "./model";
import { Monthly } from "./Monthly";

function filterText(o: Posture, s: PostureSearch): string {
  return [
    o.area_options.find((a) => a.id === s.area)?.name ?? tr("posture.rep.allAreas"),
    tr(s.all ? "posture.rep.everything" : "posture.rep.important"),
    s.supplier === "-" ? tr("posture.inHouse") : s.supplier || tr("posture.rep.allSuppliers"),
    tr(`posture.f.d${s.days ?? 30}`).toLowerCase(),
  ].join(", ");
}

const share = (r: AreaRow) => (r.due ? `${Math.round((100 * r.on_time) / r.due)}%` : "–");
const heads = () => [
  tr("posture.rep.h.area"),
  tr("posture.rep.h.apps"),
  tr("posture.rep.h.exploited"),
  tr("posture.rep.h.unapproved"),
  tr("posture.rep.h.waivers"),
  tr("posture.rep.h.uncovered"),
  tr("posture.rep.h.onTime"),
];
const areaRows = (o: Posture): (string | number)[][] =>
  o.areas.map((r) => [
    r.name || tr("posture.rep.noArea"),
    r.applications,
    r.exploited,
    r.unapproved,
    r.waivers,
    r.uncovered,
    share(r),
  ]);

function Document({ o, search, print }: { o: Posture; search: PostureSearch; print?: boolean }) {
  const t = useT();
  const me = useMe().data;
  const org = me?.tenants.find((x) => x.tenant_id === me.active_tenant?.tenant_id)?.name ?? "";
  const brief = sentences(o, search);
  const open = o.waivers.filter((w) => w.pending);
  return (
    <article className="flex max-w-4xl min-w-0 flex-col gap-6" data-testid={print ? undefined : "posture-report"}>
      <header className="flex flex-col gap-1 border-b-2 border-rule pb-3">
        <h2 className="m-0 text-[22px] font-bold">{t("posture.rep.docTitle")}</h2>
        <span className="text-muted">
          {[org, fmtDate(o.at, { day: "numeric", month: "long", year: "numeric" }), filterText(o, search)]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </header>
      <section className="flex flex-col gap-2">
        <h3 className="m-0 text-[16px] font-bold">{t("posture.rep.brief")}</h3>
        {brief.length === 0 && <p className="m-0">{t("posture.rep.nothing")}</p>}
        <ul className="m-0 flex flex-col gap-1 pl-5">
          {brief.map((s) => (
            <li key={s.key}>
              <strong>{s.n}</strong> {s.text}. <span className="text-muted">{s.detail}</span>
            </li>
          ))}
          {!o.gate_active && <li>{t("posture.noGate")}</li>}
          {!search.all && o.unrated > 0 && <li>{t("posture.unrated", { count: o.unrated })}</li>}
        </ul>
      </section>
      {open.length > 0 && (
        <section className="flex flex-col gap-2">
          <h3 className="m-0 text-[16px] font-bold">{t("posture.rep.open")}</h3>
          <ul className="m-0 flex flex-col gap-1 pl-5">
            {open.map((w) => (
              <li key={w.id}>
                {t("posture.rep.openItem", { app: w.application.title, date: giorno(w.until) })}.{" "}
                {w.waiting.length > 0 && t("posture.i.waits", { names: w.waiting.join(", ") })}
              </li>
            ))}
          </ul>
        </section>
      )}
      {o.decided.length > 0 && (
        <section className="flex flex-col gap-2">
          <h3 className="m-0 text-[16px] font-bold">{t("posture.rep.decided")}</h3>
          <ul className="m-0 flex flex-col gap-1 pl-5">
            {o.decided.map((x) => (
              <li key={x.key}>
                {t(x.accepted ? "posture.rep.accepted" : "posture.rep.rejected", {
                  app: x.application,
                  date: giorno(x.until),
                  by: x.by || t("posture.rep.someone"),
                  at: giorno(x.at),
                })}
                {x.comment && <span className="text-muted"> «{x.comment}»</span>}
              </li>
            ))}
          </ul>
        </section>
      )}
      {o.areas.length > 0 && (
        <section className="flex min-w-0 flex-col gap-2">
          <h3 className="m-0 text-[16px] font-bold">{t("posture.rep.areas")}</h3>
          <div
            className="max-w-full overflow-x-auto"
            tabIndex={print ? undefined : 0}
            role="group"
            aria-label={t("posture.rep.areas")}
          >
            <table className="w-full border-collapse text-[13px]">
              <thead>
                <tr className="border-b border-rule text-left align-bottom">
                  {heads().map((h, i) => (
                    <th key={h} className={`py-1.5 pr-3 font-semibold ${i ? "text-right" : ""}`}>
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {areaRows(o).map((r) => (
                  <tr key={String(r[0])} className="border-b border-hair">
                    {r.map((v, i) => (
                      <td key={i} className={`py-1.5 pr-3 ${i ? "text-right tabular" : ""}`}>
                        {v}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
      {o.trend.some((m) => m.due > 0) && (
        <section className="flex flex-col gap-1">
          <h3 className="m-0 text-[16px] font-bold">{t("posture.rep.trend")}</h3>
          <Trend months={o.trend} print={print} />
        </section>
      )}
    </article>
  );
}

/** Il documento fuori dall'app, sempre in chiaro: è ciò che si stampa (print.css). */
function PrintCopy({ o, search }: { o: Posture; search: PostureSearch }) {
  const [root] = useState(() => {
    const el = document.createElement("div");
    el.id = "print-root";
    el.dataset.skin = document.documentElement.dataset.skin ?? "atlante";
    el.dataset.font = document.documentElement.dataset.font ?? "atkinson";
    el.dataset.theme = "light";
    return el;
  });
  useEffect(() => {
    document.body.appendChild(root);
    return () => root.remove();
  }, [root]);
  return createPortal(<Document o={o} search={search} print />, root);
}

export function Report({ o, search, onBack }: { o: Posture; search: PostureSearch; onBack: () => void }) {
  const t = useT();
  return (
    <div className="flex min-w-0 flex-col gap-5">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className="btn btn-quiet" onClick={onBack}>
          ← {t("posture.rep.back")}
        </button>
        <button
          type="button"
          className="btn btn-primary"
          title={t("posture.rep.pdfHint")}
          onClick={() => window.print()}
        >
          {t("posture.rep.pdf")}
        </button>
        <button
          type="button"
          className="btn"
          onClick={() => downloadText(t("posture.rep.file"), csv([heads(), ...areaRows(o)]))}
        >
          {t("posture.rep.csv")}
        </button>
        <Monthly search={search} />
      </div>
      <p className="m-0 text-muted">{t("posture.rep.contains", { filters: filterText(o, search) })}</p>
      <Document o={o} search={search} />
      <PrintCopy o={o} search={search} />
    </div>
  );
}
