import { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi, type MeetingItem, type MeetingPackage } from "../../api";
import { fmtDateTime, fmtNumber } from "../../i18n/format";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { ErrorNote } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { Gruppo } from "../../components/tidy";
import "../../control-room-print.css";

// Il pacchetto della seduta: l'ordine del giorno con importo, punteggio, posizione in graduatoria, esito delle
// valutazioni e requisiti, da leggere o da stampare prima di riunirsi (@media print, vedi control-room-print.css).
// «Genera verbale» crea la pagina in Knowledge, collegata alle richieste decise.

const score = (n: number | null) => (n == null ? "—" : fmtNumber(n, { maximumFractionDigits: 1 }));

/** Il pacchetto si prepara quando c'è qualcosa all'ordine del giorno. `started`: il verbale ha qualcosa da dire. */
export function MeetingPack({ id, started }: { id: string; started: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const key = ["cabina", "seduta", id];
  const pk = useQuery({ queryKey: key, queryFn: () => portfolioApi.sessionPackage(id), retry: false });
  const minutes = useMutation({
    mutationFn: () => portfolioApi.generateMinutes(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: key }),
  });
  const [printing, setPrinting] = useState(false);
  const d = pk.data;
  if (!d || d.items.length === 0) return null;
  return (
    <section aria-label={t("work.cabina.pack.title")} className="flex flex-col" data-cabina-pack>
      <Gruppo id="seduta-pacchetto" title={t("work.cabina.pack.title")} recap={t("work.cabina.pack.recap")}>
        <div className="flex flex-wrap items-end gap-3">
          <button type="button" className="btn touch-44" onClick={() => setPrinting(true)}>
            {t("work.cabina.pack.print")}
          </button>
          {d.can_manage && started && (
            <button
              type="button"
              className="btn touch-44"
              disabled={minutes.isPending}
              onClick={() => minutes.mutate()}
            >
              {t("work.cabina.pack.minutes")}
            </button>
          )}
        </div>
        <ErrorNote error={minutes.error} />
        {minutes.data && (
          <p className="m-0 border-l-2 border-accent pl-3" role="status" data-verbale>
            {t(minutes.data.created ? "work.cabina.pack.minutesCreated" : "work.cabina.pack.minutesExists", {
              linked: minutes.data.linked,
            })}{" "}
            <Link to="/documents/$key" params={{ key: minutes.data.key }} className="font-mono text-accent underline">
              {minutes.data.key}
            </Link>
          </p>
        )}
        <Agenda d={d} />
        {printing && <PrintPackage d={d} onDone={() => setPrinting(false)} />}
      </Gruppo>
    </section>
  );
}

function Reviews({ it }: { it: MeetingItem }) {
  const t = useT();
  if (it.reviews.length === 0) return <span className="text-muted">{t("work.cabina.pack.noReviews")}</span>;
  return (
    <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
      {it.reviews.map((r, i) => (
        <li key={i} className={r.polarity === "negative" ? "text-danger" : ""}>
          {r.type}: <span className="font-semibold">{r.outcome ?? t("work.cabina.pack.reviewOpen")}</span>
        </li>
      ))}
    </ul>
  );
}

function Agenda({ d }: { d: MeetingPackage }) {
  const t = useT();
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse tabular" data-cabina-agenda>
        <caption className="sr-only">{t("work.cabina.pack.caption", { title: d.title })}</caption>
        <thead>
          <tr className="label h-9 text-left">
            <th scope="col" className="w-8 pr-2">
              #
            </th>
            <th scope="col" className="px-2">
              {t("budget.rank.col.request")}
            </th>
            <th scope="col" className="px-2 text-right">
              {t("work.cabina.pack.amount")}
            </th>
            <th scope="col" className="px-2 text-right">
              {t("budget.rank.col.score")}
            </th>
            <th scope="col" className="px-2 text-right">
              {t("work.cabina.pack.position")}
            </th>
            <th scope="col" className="px-2">
              {t("work.cabina.pack.reviews")}
            </th>
            <th scope="col" className="px-2">
              {t("work.cabina.pack.requirements")}
            </th>
            <th scope="col" className="pl-2">
              {t("work.cabina.pack.outcome")}
            </th>
          </tr>
        </thead>
        <tbody>
          {d.items.map((it, i) => (
            <tr key={it.element_id} className="border-b border-hair align-top text-[13px]">
              <td className="py-2 pr-2 font-mono">{i + 1}</td>
              <td className="px-2 py-2">
                <Link
                  to="/e/$key"
                  params={{ key: it.key }}
                  className="font-medium text-fg no-underline hover:underline"
                >
                  {it.title}
                </Link>
                <span className="block font-mono text-[11.5px] text-accent">
                  {it.key}
                  {it.is_mandatory ? ` · ${t("budget.rank.row.mandatory")}` : ""}
                </span>
              </td>
              <td className="px-2 py-2 text-right font-mono whitespace-nowrap">{moneyExact(it.amount_cents)}</td>
              <td className="px-2 py-2 text-right font-mono">{score(it.score)}</td>
              <td className="px-2 py-2 text-right font-mono">{it.position ?? "—"}</td>
              <td className="px-2 py-2">
                <Reviews it={it} />
              </td>
              <td className="px-2 py-2 font-mono whitespace-nowrap">
                {it.requirements.total > 0
                  ? t("work.cabina.pack.reqOf", { done: it.requirements.verified, total: it.requirements.total })
                  : "—"}
              </td>
              <td className="py-2 pl-2">
                {it.outcome ? (
                  <span className="font-semibold">{t(`work.governance.outcome.${it.outcome}` as Key)}</span>
                ) : (
                  <span className="text-muted">{t("work.cabina.pack.pending")}</span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="text-[13px] font-semibold">
            <td colSpan={2} className="py-2 pr-2">
              {t("work.cabina.pack.total")}
            </td>
            <td className="px-2 py-2 text-right font-mono">{moneyExact(d.total_cents)}</td>
            <td colSpan={5} />
          </tr>
        </tfoot>
      </table>
    </div>
  );
}

/** Il pacchetto da stampare sta in #print-root, fuori dall'app (print.css nasconde il resto). */
function PrintPackage({ d, onDone }: { d: MeetingPackage; onDone: () => void }) {
  const t = useT();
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
    const prev = document.title;
    document.title = d.title;
    const done = () => onDone();
    window.addEventListener("afterprint", done);
    const timer = window.setTimeout(() => window.print(), 150);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("afterprint", done);
      document.title = prev;
      root.remove();
    };
  }, [root, onDone, d.title]);
  return createPortal(
    <div className="cabina-print">
      <header>
        <h1>{d.title}</h1>
        <p>
          {d.body} · {fmtDateTime(d.scheduled_at)}
          {d.location ? ` · ${d.location}` : ""}
        </p>
        <p>{t("work.cabina.pack.printHead", { count: d.items.length, total: moneyExact(d.total_cents) })}</p>
      </header>
      <table>
        <thead>
          <tr>
            <th>#</th>
            <th>{t("budget.rank.col.request")}</th>
            <th>{t("work.cabina.pack.amount")}</th>
            <th>{t("budget.rank.col.score")}</th>
            <th>{t("work.cabina.pack.position")}</th>
            <th>{t("work.cabina.pack.reviews")}</th>
            <th>{t("work.cabina.pack.requirements")}</th>
            <th>{t("work.cabina.pack.outcome")}</th>
          </tr>
        </thead>
        <tbody>
          {d.items.map((it, i) => (
            <tr key={it.element_id}>
              <td>{i + 1}</td>
              <td>
                <strong>{it.key}</strong> {it.title}
              </td>
              <td>{moneyExact(it.amount_cents)}</td>
              <td>{score(it.score)}</td>
              <td>{it.position ?? "—"}</td>
              <td>
                {it.reviews.length
                  ? it.reviews.map((r) => `${r.type}: ${r.outcome ?? t("work.cabina.pack.reviewOpen")}`).join("; ")
                  : "—"}
              </td>
              <td>
                {it.requirements.total > 0
                  ? t("work.cabina.pack.reqOf", { done: it.requirements.verified, total: it.requirements.total })
                  : "—"}
              </td>
              <td>{it.outcome ? t(`work.governance.outcome.${it.outcome}` as Key) : t("work.cabina.pack.pending")}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>,
    root,
  );
}
