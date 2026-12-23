// La riga di un'applicazione in «Pipeline»: che cosa fare, da quanto aspetta, com'è andato il ramo principale, quanti rami
// ci sono. Le modifiche che aspettano si aprono sul posto, ognuna con ciò che si può fare.
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { fmtNumber } from "../../i18n/format";
import type { Line, Waiting } from "../../api/pipelinesApi";
import { DoOnBranch } from "../devsecops/Development";
import { Apri, Mono } from "../devsecops/parts";
import { joined } from "../fleet/words";
import { alsoText, brokenText, reasonText, waitText, whatToDo } from "./words";

export function PipelineRow({ l, now, days }: { l: Line; now: string; days: number }) {
  const t = useT();
  const broken = l.state === "broken";
  return (
    <li
      data-testid={`line-${l.application?.key ?? l.title}`}
      className="grid grid-cols-1 gap-x-5 gap-y-2 border-t border-hair py-3 first:border-t-0 md:grid-cols-[minmax(0,1.2fr)_minmax(0,1.6fr)_8.5rem_9rem]"
    >
      <Whose l={l} />
      <div className="min-w-0 [overflow-wrap:anywhere]">
        <b className={broken ? "text-danger" : ""}>{whatToDo(l)}</b>
        {broken
          ? l.broken.map((b) => (
              <span key={b.service} className="block text-[13px]">
                {brokenText(b, now, l.services > 1)}{" "}
                {b.url && (
                  <a href={b.url} target="_blank" rel="noreferrer">
                    {t("pipelines.openRun")}
                  </a>
                )}
              </span>
            ))
          : l.since && <span className="block text-[13px] text-muted">{waitText(l, now)}</span>}
        {alsoText(l) && <span className="block text-[13px] text-muted">{alsoText(l)}</span>}
        {l.waiting.length > 0 && <Changes l={l} />}
      </div>
      <Main l={l} />
      <Counts l={l} days={days} />
    </li>
  );
}

function Whose({ l }: { l: Line }) {
  const t = useT();
  const a = l.application;
  if (!a)
    return (
      <span className="min-w-0 [overflow-wrap:anywhere]">
        <b>{l.title}</b>
        <span className="block text-[12.5px] text-muted">
          {t("pipelines.loose")}. <Link to="/settings/links">{t("pipelines.looseGo")}</Link>
        </span>
      </span>
    );
  return (
    <span className="min-w-0">
      <Link
        to="/devsecops/applications/$key"
        params={{ key: a.key }}
        hash="branches"
        className="nome font-bold [overflow-wrap:anywhere]"
      >
        {a.title}
      </Link>
      <span className="block text-[12.5px] text-muted">
        {joined(a.area || tr("fleet.noArea"), a.assets.map((x) => x.title).join(", "))}
      </span>
    </span>
  );
}

/** Le modifiche che aspettano: le più vecchie, con il motivo e il passo che le fa andare avanti. */
function Changes({ l }: { l: Line }) {
  const t = useT();
  return (
    <details className="mt-1 text-[13.5px]">
      <summary className="touch-44 cursor-pointer text-accent">
        {t("pipelines.show", { count: l.review + l.fix })}
      </summary>
      <ul className="m-0 mt-1 flex list-none flex-col gap-2.5 border-l-2 border-hair p-0 pl-3">
        {l.waiting.map((w) => (
          <Change key={w.id} w={w} service={l.services > 1} />
        ))}
      </ul>
      {l.review + l.fix > l.waiting.length && l.application && (
        <Link
          to="/devsecops/applications/$key"
          params={{ key: l.application.key }}
          hash="branches"
          className="mt-2 inline-block"
        >
          {t("pipelines.showAll")}
        </Link>
      )}
    </details>
  );
}

function Change({ w, service }: { w: Waiting; service: boolean }) {
  return (
    <li className="flex min-w-0 flex-col items-start gap-1">
      <span className="min-w-0">
        {w.title ? <b>{w.title}</b> : <Mono>{w.ref}</Mono>}{" "}
        <span className="text-muted">{joined(w.number > 0 ? `#${w.number}` : "", service ? w.service : "")}</span>
        <span className="block">{reasonText(w)}</span>
      </span>
      {w.attention ? (
        <DoOnBranch b={w} />
      ) : (
        w.url && <Apri url={w.url} label={w.kind === "pull_request" ? tr("panels.dev.open_pr") : undefined} />
      )}
    </li>
  );
}

/** Gli ultimi esiti del ramo principale: quelli non passati sono più alti, non solo di un altro colore. */
function Main({ l }: { l: Line }) {
  const t = useT();
  const failed = l.results.filter((r) => r.failed).length;
  return (
    <span className="flex min-w-0 flex-col gap-1">
      {l.results.length > 0 && (
        <span
          role="img"
          aria-label={t("pipelines.main.label", { count: l.results.length, failed })}
          className="flex h-[18px] items-end gap-[3px]"
        >
          {l.results.map((r, i) => (
            <span
              key={r.at + i}
              className={`w-[7px] rounded-[1px] ${r.failed ? "h-[18px] bg-danger" : "h-[9px] bg-ok opacity-60"}`}
            />
          ))}
        </span>
      )}
      <span className={`text-[12.5px] ${l.broken.length > 0 ? "text-danger" : "text-muted"}`}>
        {t(
          l.broken.length > 0
            ? "pipelines.main.broken"
            : l.results.length > 0
              ? "pipelines.main.fine"
              : "pipelines.main.unknown",
        )}
      </span>
    </span>
  );
}

function Counts({ l, days }: { l: Line; days: number }) {
  const t = useT();
  const cells: [number, string, string?, string?][] = [
    [l.going, t("pipelines.n.going")],
    [l.stale, t("pipelines.n.stale", { count: l.stale }), t("pipelines.n.staleNote", { count: days })],
  ];
  return (
    <span className="grid grid-cols-2 gap-2">
      {cells.map(([n, label, note]) => (
        <span key={label} className="min-w-0" title={note}>
          <b className={`block tabular ${n === 0 ? "font-normal text-muted" : ""}`}>{fmtNumber(n)}</b>
          <span className="block text-[12.5px] text-muted">{label}</span>
        </span>
      ))}
    </span>
  );
}
