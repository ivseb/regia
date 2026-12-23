// La mappa: Internet in cima, sotto le applicazioni da cui si può entrare e, sotto ognuna, quelle a cui portano. È un
// elenco annidato: si legge anche da telefono, da tastiera e con un lettore di schermo.
import { useCallback, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { AppMeta, AskNote } from "../posture/items";
import { LongList } from "../posture/LongList";
import { DecisionToast, useDecisions } from "../posture/useDecisions";
import { giorno } from "../devsecops/parts";
import { ErrorNote } from "../../components/ui";
import { allNodes, everyApp } from "../../lib/reach";
import type { ReachApp, ReachBranch, ReachCounts, ReachMap as Map, ReachNode } from "../../api/reachApi";
import { ReachDetail } from "./ReachDetail";
import { PriorityTag, whyText } from "./parts";

type Open = { onOpen: (id: string) => void };
/** La linea che scende e il trattino che porta alla voce. */
const TREE = "border-l-2 border-hair pl-4";
const TWIG =
  "relative before:absolute before:top-[23px] before:left-[-16px] before:w-3 before:border-t-2 before:border-hair before:content-['']";

export function ReachMap({ m, onComplete }: { m: Map; onComplete?: () => void }) {
  const t = useT();
  const d = useDecisions();
  const [open, setOpen] = useState("");
  const close = useCallback(() => setOpen(""), []);
  const shown = open ? everyApp(m).find((a) => a.application.id === open) : undefined;
  const nothing = m.branches.length + m.others.length + m.crossed.length + m.healthy.length === 0;
  return (
    <div className="flex min-w-0 flex-col gap-7">
      <ErrorNote error={d.error} />
      <Counts c={m.counts} onComplete={onComplete} />
      {nothing && <p className="m-0 text-[16px]">{t("reach.m.nothing")}</p>}
      {!nothing && m.branches.length === 0 && <p className="m-0 text-[16px]">{t("reach.m.none")}</p>}
      {m.branches.length > 0 && (
        <Block title={t("reach.m.start")} note={t("reach.m.startNote")} testid="reach-branches">
          <span className="self-start border-2 border-rule px-2 py-0.5 font-semibold">{t("reach.m.internet")}</span>
          <LongList
            items={m.branches}
            name={(b) => b.application.title}
            className={`ml-4 ${TREE}`}
            render={(b) => <Branch key={b.application.id} b={b} onOpen={setOpen} />}
          />
        </Block>
      )}
      {m.others.length > 0 && (
        <Block title={t("reach.m.others")} note={t("reach.m.othersNote")} testid="reach-others">
          <Flat items={m.others} onOpen={setOpen} />
        </Block>
      )}
      {m.crossed.length > 0 && (
        <Block title={t("reach.m.crossed")} testid="reach-crossed">
          <Flat items={m.crossed} onOpen={setOpen} />
        </Block>
      )}
      {m.healthy.length > 0 && (
        <details data-testid="reach-healthy">
          <summary className="cursor-pointer font-semibold">
            {t("reach.m.healthy", { count: m.healthy.length })}
          </summary>
          <div className="pt-3">
            <Flat items={m.healthy} onOpen={setOpen} />
          </div>
        </details>
      )}
      {shown && <ReachDetail a={shown} d={d} secures={m.secures} onClose={close} />}
      <DecisionToast d={d} />
    </div>
  );
}

function Counts({ c, onComplete }: { c: ReachCounts; onComplete?: () => void }) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-wrap gap-x-9 gap-y-4 p-0" aria-label={t("reach.n.region")}>
      {(["now", "open", "reached", "unknown"] as const)
        .filter((k) => k === "now" || c[k] > 0)
        .map((k) => (
          <li key={k} className="flex max-w-[210px] flex-col gap-0.5">
            <span
              className={`text-[34px] leading-none font-bold tracking-[-0.02em] tabular ${k === "now" && c.now > 0 ? "text-danger" : ""}`}
            >
              {c[k]}
            </span>
            <span className="text-muted">
              {t(`reach.n.${k}`, { count: c[k] })}
              {k === "unknown" && onComplete && (
                <>
                  {" "}
                  <button type="button" className="text-accent underline" onClick={onComplete}>
                    {t("reach.n.complete")}
                  </button>
                </>
              )}
            </span>
          </li>
        ))}
    </ul>
  );
}

function Block(p: { title: string; note?: string; testid: string; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={p.title} data-testid={p.testid}>
      <h2 className="m-0 text-[17px] font-bold">{p.title}</h2>
      {p.note && <p className="m-0 mb-1 text-muted">{p.note}</p>}
      {p.children}
    </section>
  );
}

function AppLine({ a, onOpen, quiet, children }: Open & { a: ReachApp; quiet?: boolean; children: ReactNode }) {
  const t = useT();
  const name = a.application.title;
  return (
    <div className="flex flex-col gap-2 py-3 md:flex-row md:items-start md:gap-6">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <Link to="/devsecops/applications/$key" params={{ key: a.application.key }} className="font-semibold">
            {name}
          </Link>
          <PriorityTag p={a.priority} />
        </span>
        {children}
      </div>
      {a.priority && (
        <button
          type="button"
          className={`btn shrink-0 self-start ${quiet ? "btn-quiet max-md:pl-0" : ""}`}
          aria-label={t("reach.m.detailsOf", { name })}
          onClick={() => onOpen(a.application.id)}
        >
          {t("reach.m.details")}
        </button>
      )}
    </div>
  );
}

export function DueText({ a }: { a: ReachApp }) {
  const t = useT();
  const [now] = useState(() => Date.now());
  if (!a.due_at) return null;
  const late = new Date(a.due_at).getTime() < now;
  return (
    <span className={late ? "font-semibold text-danger" : ""}>
      {t(late ? "reach.m.late" : "reach.m.due", { date: giorno(a.due_at) })}
    </span>
  );
}

function Branch({ b, onOpen }: Open & { b: ReachBranch }) {
  const t = useT();
  return (
    <li className={`border-b border-hair last:border-b-0 ${TWIG}`} data-testid={`reach-${b.application.key}`}>
      <AppLine a={b} onOpen={onOpen}>
        <span>{whyText(b)}</span>
        <span>
          <DueText a={b} />{" "}
          {b.frees > 0 && <strong className="font-semibold">{t("reach.m.frees", { count: b.frees })}</strong>}
        </span>
        <AskNote ask={b.ask} />
        <AppMeta a={b.application} />
      </AppLine>
      {b.reached.length > 0 && (
        <div className="flex flex-col gap-1 pb-3">
          <span className="text-muted">{t("reach.m.leads", { count: b.total })}</span>
          <Nodes list={b.reached} onOpen={onOpen} />
        </div>
      )}
    </li>
  );
}

const FIRST = 4;

function Nodes({ list, onOpen }: Open & { list: ReachNode[] }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const rest = list.length - FIRST;
  return (
    <ul className={`m-0 ml-2 list-none p-0 ${TREE}`}>
      {(all ? list : list.slice(0, FIRST)).map((n) => (
        <li key={n.application.id} className={TWIG}>
          <AppLine a={n} onOpen={onOpen} quiet>
            {/* Che ci si arriva lo dice già il ramo. */}
            {n.priority && <span>{whyText({ ...n, why: n.why.filter((w) => w !== "reached") }, 2)}</span>}
          </AppLine>
          {/* Più in là si guarda solo se serve: il ramo resta corto. */}
          {n.reached.length > 0 && (
            <details className="pb-2">
              <summary className="cursor-pointer text-muted">
                {t("reach.m.leads", { count: allNodes(n.reached).length })}
              </summary>
              <Nodes list={n.reached} onOpen={onOpen} />
            </details>
          )}
        </li>
      ))}
      {rest > 0 && !all && (
        <li className="py-2">
          <button type="button" className="btn btn-quiet" onClick={() => setAll(true)}>
            {t("reach.m.more", { count: rest })}
          </button>
        </li>
      )}
    </ul>
  );
}

function Flat({ items, onOpen }: Open & { items: ReachApp[] }) {
  return (
    <LongList
      items={items}
      name={(a) => a.application.title}
      render={(a) => (
        <li key={a.application.id} className="border-b border-hair" data-testid={`reach-${a.application.key}`}>
          <AppLine a={a} onOpen={onOpen}>
            <span>
              {whyText(a)} <DueText a={a} />
            </span>
            <AskNote ask={a.ask} />
            <AppMeta a={a.application} />
          </AppLine>
        </li>
      )}
    />
  );
}
