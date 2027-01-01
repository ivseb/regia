import { moduleOn } from "../../modules";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { opensGovernance } from "../../lib/orgReach";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { type Todo } from "../../api/todoApi";
import { SECTION_ID } from "./TodoParts";
import { MORE_SECTIONS, sectionItems } from "./TodoSections";
import { CONDITIONS_ID } from "./TodoConditions";
import { AGENDA_ID } from "../agenda/DaFareAgenda";
import { accessApi } from "../../api/accessApi";

/** L'ordine delle sezioni nella pagina, per la barra dei salti. */
const ORDER: string[] = [
  SECTION_ID.decisions,
  SECTION_ID.requests,
  SECTION_ID.meetings,
  SECTION_ID.deadlines,
  SECTION_ID.risks,
  CONDITIONS_ID,
  AGENDA_ID,
  SECTION_ID.reviews,
  SECTION_ID.verify,
  SECTION_ID.impacts,
  SECTION_ID.projects,
  SECTION_ID.time,
  SECTION_ID.tests,
  SECTION_ID.security,
  SECTION_ID.audit,
  SECTION_ID.checks,
  SECTION_ID.setup,
  SECTION_ID.readings,
  SECTION_ID.auditWatch,
  SECTION_ID.waiting,
  SECTION_ID.mentions,
  SECTION_ID.config,
];

export function JumpBar({ data, hasToday }: { data: Todo; hasToday: boolean }) {
  const t = useT();
  const c = data.counts;
  const hoursOn = moduleOn(useMe().data, "timesheet");
  // La revisione degli accessi sta a parte: il conteggio «N cose aspettano te» (/todo/count) non la comprende.
  const access = useQuery({ queryKey: ["access", "mine"], queryFn: accessApi.mine, staleTime: 30_000 });
  const accessN = (access.data?.items ?? []).filter((i) => i.decision === "pending").length;
  const items = [
    { id: SECTION_ID.decisions, label: t("todo.jumpTo.decisions"), n: c.decisions },
    { id: SECTION_ID.reviews, label: t("todo.jumpTo.reviews"), n: c.reviews },
    { id: SECTION_ID.verify, label: t("todo.jumpTo.verify"), n: c.verifications },
    { id: SECTION_ID.impacts, label: t("todo.jumpTo.impacts"), n: c.impacts },
    { id: SECTION_ID.time, label: t(hoursOn ? "todo.jumpTo.time" : "todo.jumpTo.reports"), n: c.time + c.reports },
    { id: SECTION_ID.mentions, label: t("todo.jumpTo.mentions"), n: c.mentions },
    { id: SECTION_ID.config, label: t("todo.jumpTo.config"), n: c.config_changes },
    // Le sezioni aggiunte, nell'ordine della pagina.
    ...MORE_SECTIONS.map((x) => ({
      id: x.id,
      label: t(`todo.jumpTo.${x.key}` as const),
      n:
        x.key === "checks" || x.key === "setup"
          ? sectionItems(data, x.key).length
          : ((c[x.key as keyof typeof c] as number | undefined) ?? 0),
    })),
    { id: CONDITIONS_ID, label: t("todo.jumpTo.conditions"), n: c.conditions ?? 0 },
    { id: AGENDA_ID, label: t("todo.jumpTo.agenda"), n: c.agenda ?? 0 },
  ]
    .filter((x) => x.n > 0)
    .sort((a, b) => ORDER.indexOf(a.id) - ORDER.indexOf(b.id));
  if (accessN > 0) items.push({ id: "revisioni-accessi", label: t("todo.jumpTo.access"), n: accessN });
  if (hasToday) items.unshift({ id: SECTION_ID.today, label: t("todo.sec.today"), n: 0 });
  // Con una sezione sola la barra ripeterebbe il titolo che sta subito sotto: serve per saltare tra più sezioni.
  const [expanded, setExpanded] = useState(false);
  if (items.length < 2) return null;
  const compact = items.length > 6;
  return (
    <nav aria-label={t("todo.jump")} className="ux-jumps" data-testid="dafare-salti">
      {(compact && !expanded ? items.slice(0, 5) : items).map((x) => (
        <a
          key={x.id}
          href={`#${x.id}`}
          className="inline-flex min-h-11 shrink-0 items-center gap-1.5 whitespace-nowrap text-[13.5px] text-fg no-underline hover:text-accent hover:underline md:min-h-7"
        >
          {x.label}
          {x.n > 0 && <span className="font-mono text-[12px] font-semibold text-accent tabular">{x.n}</span>}
        </a>
      ))}
      {compact && (
        <button
          type="button"
          className="touch-44 text-[13px] font-semibold text-accent hover:underline"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t("ux.jumpLess") : t("ux.jumpMore", { n: items.length - 5 })}
        </button>
      )}
    </nav>
  );
}

export function EmptyDone({ data, work }: { data: Todo; work: number }) {
  const t = useT();
  const governance = opensGovernance(useMe().data);
  const m = data.next_meeting;
  const u = data.unowned_vulns;
  // Con vulnerabilità senza assegnatario «Hai finito» sarebbe falso: niente è tuo, ma c'è da fare.
  // Con lavoro aperto o rilasci in corso nemmeno «Niente è assegnato a te» sarebbe vero.
  const open = work > 0 || (data.releases?.planned ?? 0) > 0 || (data.to_decide?.count ?? 0) > 0;
  const title =
    work > 0
      ? t("todo.empty.titleWork")
      : u
        ? t("todo.empty.titleUnowned")
        : open
          ? t("todo.empty.titleUnowned")
          : t("todo.empty.title");
  return (
    <section
      aria-label={title}
      className={`flex max-w-2xl flex-col gap-2 border-l-2 pl-4 ${u || open ? "border-flag" : "border-ok"}`}
    >
      <h2 className="m-0 text-[19px] font-bold">{title}</h2>
      {m && (
        <p className="m-0">
          {t("todo.empty.next", {
            body: m.body,
            when: fmtDateTime(m.at, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }),
          })}
        </p>
      )}
      <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
        <Link to="/notifications" className="text-accent underline">
          {t("todo.empty.activity")}
        </Link>
        {governance && (
          <Link to="/governance" className="text-accent underline">
            {t("todo.empty.governance")}
          </Link>
        )}
      </p>
    </section>
  );
}
