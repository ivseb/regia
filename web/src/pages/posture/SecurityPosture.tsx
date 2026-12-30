// «Sicurezza in sintesi» (/devsecops/posture): che cosa deve sapere e decidere chi risponde della sicurezza, una riga
// per domanda. Una riga aperta mostra le applicazioni e che cosa si può fare; senza niente da dire la riga non c'è.
import { useCallback, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { crumbs } from "../../lib/crumbs";
import { useT } from "../../i18n/react";
import { EmptyFleet, useNoApplications } from "../fleet/EmptyFleet";
import { usePlatforms } from "../reach/data";
import { Filters } from "./Filters";
import { ClosureDialog } from "./ClosureDialog";
import { ClosureRow, CoverageRow, ExploitedRow, InstallRow, SilentRow, StoppedRow, WaiverRow } from "./items";
import { ExpiryDialog } from "./ExpiryDialog";
import { LibraryDialog } from "./Library";
import { LongList } from "./LongList";
import { Report } from "./Report";
import { sentences, type Sentence } from "./sentences";
import { Trend } from "./Trend";
import { DecisionToast, useDecisions, type Decisions } from "./useDecisions";
import { WaiverDialog } from "./WaiverDialog";
import {
  expiring,
  postureApi,
  requests,
  toFilter,
  uncovered,
  unseen,
  type Closure,
  type LineKey,
  type Posture,
  type PostureSearch,
  type Waiver,
} from "./model";

/** Dalla sintesi alla mappa con gli stessi filtri. */
const reachSearch = ({ area, supplier, all }: PostureSearch) => ({ area, supplier, all });

type Open = { onWaiver: (w: Waiver) => void; onClosure: (c: Closure) => void };
type Props = { search: PostureSearch; onSearch: (s: PostureSearch) => void };

export function SecurityPosturePage({ search, onSearch }: Props) {
  const t = useT();
  const d = useDecisions();
  const [waiver, setWaiver] = useState<Waiver | null>(null);
  const [closure, setClosure] = useState<Closure | null>(null);
  const [library, setLibrary] = useState(false);
  const closeWaiver = useCallback(() => setWaiver(null), []);
  const closeClosure = useCallback(() => setClosure(null), []);
  const closeLibrary = useCallback(() => setLibrary(false), []);
  const filter = toFilter(search);
  const q = useQuery({
    queryKey: ["posture", filter],
    queryFn: () => postureApi.get(filter),
    placeholderData: keepPreviousData,
  });
  const o = q.data;
  const none = useNoApplications(o?.applications === 0);
  const reporting = !!search.report && !!o;
  return (
    <>
      <PageHeader
        path={crumbs("devsecops")}
        title={t(reporting ? "posture.rep.ready" : "posture.title")}
        aiuto={reporting ? undefined : t("posture.help")}
        actions={
          !reporting && (
            <>
              <Link to="/devsecops/reach" search={reachSearch(search)} className="btn btn-quiet no-underline">
                {t("reach.short")}
              </Link>
              <button type="button" className="btn btn-quiet" onClick={() => setLibrary(true)}>
                {t("posture.where")}
              </button>
              <button type="button" className="btn" disabled={!o} onClick={() => onSearch({ ...search, report: true })}>
                {t("posture.report")}
              </button>
            </>
          )
        }
      />
      <div className="flex max-w-5xl min-w-0 flex-col gap-5 px-4 pt-2 pb-24 md:px-7" data-testid="posture">
        <ErrorNote error={q.error ?? d.error} />
        {reporting ? (
          <Report o={o} search={search} onBack={() => onSearch({ ...search, report: undefined })} />
        ) : (
          <>
            {none && <EmptyFleet why={t("ea.first.why.posture")} />}
            {!none && <Filters o={o} search={search} onSearch={onSearch} />}
            {q.isPending && <Loading rows={5} />}
            {o && !none && (
              <Lines o={o} search={search} onSearch={onSearch} d={d} onWaiver={setWaiver} onClosure={setClosure} />
            )}
          </>
        )}
      </div>
      {waiver &&
        (waiver.pending ? (
          <WaiverDialog w={waiver} d={d} onClose={closeWaiver} />
        ) : (
          <ExpiryDialog w={waiver} d={d} onClose={closeWaiver} />
        ))}
      {closure && <ClosureDialog c={closure} d={d} onClose={closeClosure} />}
      {library && <LibraryDialog onClose={closeLibrary} />}
      <DecisionToast d={d} />
    </>
  );
}

function Lines({ o, search, onSearch, d, onWaiver, onClosure }: Props & Open & { o: Posture; d: Decisions }) {
  const t = useT();
  const lines = sentences(o, search);
  const quiet = lines.every((l) => l.key === "trend");
  const toggle = (key: LineKey) => onSearch({ ...search, open: search.open === key ? undefined : key });
  return (
    <div className="flex min-w-0 flex-col">
      {quiet && (
        <p className="m-0 border-t border-hair py-5 text-[16px]">
          {t(o.applications === 0 ? "posture.noApps" : "posture.empty")}
        </p>
      )}
      {lines.map((l, i) => (
        <Line
          key={l.key}
          l={l}
          open={search.open === l.key && l.key !== "reach"}
          primary={i === 0 && l.waiting > 0}
          onToggle={toggle}
          action={
            l.key === "reach" && (
              <Link
                to="/devsecops/reach"
                search={reachSearch(search)}
                className="btn no-underline max-md:col-span-2 max-md:justify-center"
              >
                {t("reach.lineSee")}
              </Link>
            )
          }
        >
          <Content line={l.key} o={o} d={d} onWaiver={onWaiver} onClosure={onClosure} />
        </Line>
      ))}
      <Gaps o={o} search={search} onSearch={onSearch} />
    </div>
  );
}

function Line({
  l,
  open,
  primary,
  onToggle,
  action,
  children,
}: {
  l: Sentence;
  open: boolean;
  primary: boolean;
  onToggle: (key: LineKey) => void;
  /** Al posto del pulsante che apre la riga: ciò che c'è da vedere sta in un'altra pagina. */
  action?: React.ReactNode;
  children: React.ReactNode;
}) {
  const t = useT();
  const id = `posture-${l.key}`;
  return (
    <section className="border-t border-hair py-4" aria-labelledby={id} data-testid={id}>
      <div className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-2 md:grid-cols-[76px_1fr_auto]">
        <span
          className={`text-[34px] leading-none font-bold tracking-[-0.02em] tabular max-md:self-start max-md:text-[28px] ${l.urgent ? "text-danger" : ""}`}
        >
          {l.n}
        </span>
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 id={id} className="m-0 text-[17px] leading-snug font-semibold">
            <span className="sr-only">{l.n} </span>
            {l.text}
          </h2>
          <span className="text-muted">
            {l.waiting > 0 && <strong className="text-fg">{t("posture.waiting", { count: l.waiting })} </strong>}
            {l.detail}
          </span>
        </div>
        {action || (
          <button
            type="button"
            className={`btn max-md:col-span-2 max-md:justify-center ${primary && !open ? "btn-primary" : ""}`}
            aria-expanded={open}
            aria-describedby={id}
            onClick={() => onToggle(l.key)}
          >
            {t(
              open
                ? "posture.close"
                : l.key === "trend"
                  ? "posture.seeTrend"
                  : l.waiting > 0
                    ? "posture.decideSee"
                    : "posture.see",
            )}
          </button>
        )}
      </div>
      {open && <div className="pt-3 md:pl-[92px]">{children}</div>}
    </section>
  );
}

function Content({ line, o, d, onWaiver, onClosure }: Open & { line: LineKey; o: Posture; d: Decisions }) {
  const common = { d, secures: o.secures };
  if (line === "trend") return <Trend months={o.trend} />;
  if (line === "exploited")
    return (
      <LongList
        items={o.exploited}
        name={(x) => x.application.title}
        render={(x) => (
          <ExploitedRow key={x.application.id} x={x} waivers={o.waivers} onWaiver={onWaiver} {...common} />
        )}
      />
    );
  if (line === "coverage")
    return (
      <LongList
        items={uncovered(o)}
        name={(x) => x.application.title}
        render={(x) => <CoverageRow key={x.application.id} x={x} {...common} />}
      />
    );
  if (line === "unapproved")
    return (
      <LongList
        items={unseen(o)}
        name={(x) => x.application.title}
        render={(x) => <InstallRow key={x.id} x={x} {...common} />}
      />
    );
  return (
    <ul className="m-0 list-none border-t border-hair p-0">
      {line === "requests" && requests(o).map((w) => <WaiverRow key={w.id} w={w} d={d} onWaiver={onWaiver} />)}
      {line === "closures" && o.closures.map((c) => <ClosureRow key={c.id} c={c} d={d} onOpen={onClosure} />)}
      {line === "expiring" && expiring(o).map((w) => <WaiverRow key={w.id} w={w} d={d} onWaiver={onWaiver} />)}
      {line === "silent" && o.stopped > 0 && <StoppedRow count={o.stopped} />}
      {line === "silent" && o.silent.map((x) => <SilentRow key={x.id} x={x} />)}
    </ul>
  );
}

/** Ciò che la pagina non può dire, detto: applicazioni senza criticità, nessun controllo prima del rilascio. */
function Gaps({ o, search, onSearch }: Props & { o: Posture }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const describes = !!usePlatforms().data?.can_manage;
  const configures = ["*", "tenant.admin", "devsecops.admin"].some((p) => perms.includes(p));
  const hidden = !search.all && (o.unrated > 0 || (o.applications === 0 && o.total > 0));
  const unlisted = !o.public_lists && configures;
  if (o.gate_active && !hidden && o.reach.unknown === 0 && !unlisted) return null;
  return (
    <div className="flex flex-col gap-2 border-t border-hair pt-4 text-muted" data-testid="posture-gaps">
      {hidden && (
        <p className="m-0">
          {o.unrated > 0 && `${t("posture.unrated", { count: o.unrated })} `}
          <button type="button" className="text-accent underline" onClick={() => onSearch({ ...search, all: true })}>
            {t("posture.showAll")}
          </button>
        </p>
      )}
      {o.reach.unknown > 0 && (
        <p className="m-0">
          {t("reach.gap", { count: o.reach.unknown })}{" "}
          {describes && (
            <Link to="/devsecops/reach" search={{ view: "missing" }} className="text-accent underline">
              {t("reach.n.complete")}
            </Link>
          )}
        </p>
      )}
      {unlisted && (
        <p className="m-0">
          {t("posture.noLists")}{" "}
          <Link to="/settings/vulnerabilities" className="text-accent underline">
            {t("posture.noListsSet")}
          </Link>
        </p>
      )}
      {!o.gate_active && (
        <p className="m-0">
          {t("posture.noGate")}{" "}
          {configures && (
            <Link to="/settings/gate" className="text-accent underline">
              {t("posture.noGateSet")}
            </Link>
          )}
        </p>
      )}
    </div>
  );
}
