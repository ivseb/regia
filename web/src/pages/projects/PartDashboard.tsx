// Il cruscotto della parte: ciò che serve a chi la segue per gestirla. In testa i numeri che contano (avanzamento,
// prossima milestone, conti, rischi); poi la parte nel tempo, i conti mese per mese con le persone, i rischi della
// parte. E «le parti che segui»: l'elenco delle proprie parti su tutti i progetti aperti.
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";
import { riskApi } from "../../api/riskApi";
import { ItemLink, ProgressBar } from "./shared";
import { ConfirmStep } from "../../components/ConfirmStep";
import { RiskAdd } from "./ProjectRisks";
import { projectKeys, projectsApi, type PlanItem, type PlanItemView } from "../../api/projectsApi";

const DAY = 86400000;
const day = (iso: string) => new Date(iso.slice(0, 10) + "T00:00:00Z").getTime();
const hours = (minutes: number) => (Math.round(minutes / 6) / 10).toLocaleString("it-IT");

/** La prossima milestone non raggiunta della parte (la più vicina). */
function nextOf(milestones: PlanItem[]): PlanItem | undefined {
  return milestones
    .filter((m) => m.end && m.state_category !== "done" && m.state_category !== "cancelled")
    .sort((a, b) => (a.end! < b.end! ? -1 : 1))[0];
}

function Figure({ label, children, hint }: { label: string; children: React.ReactNode; hint?: React.ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1 border-l-2 border-hair pl-3">
      <span className="label text-muted">{label}</span>
      <span className="min-w-0 break-words text-[18px] leading-snug">{children}</span>
      {hint && <span className="text-[12.5px] text-muted">{hint}</span>}
    </div>
  );
}

/**
 * I numeri della parte, in una riga: dove sono, cosa viene dopo, quanto ho speso, cosa mi preoccupa. Prima che la parte
 * sia accettata avanzamento, conti e milestone da fissare non dicono niente: restano le date, se ci sono.
 */
export function PartHeadline({ item, milestones }: { item: PlanItemView; milestones: PlanItem[] }) {
  const t = useT();
  const q = useQuery({ queryKey: projectKeys.part(item.id), queryFn: () => projectsApi.part(item.id) });
  const board = useQuery({ queryKey: projectKeys.partBoard(item.id), queryFn: () => projectsApi.partBoard(item.id) });
  const parts = q.data;
  const part = parts?.parts[0];
  const next = nextOf(milestones);
  const money = !!part && !!parts && (part.can_plan || parts.can_see_money);
  const spent = part ? part.actual_cents + part.committed_cents : 0;
  const pct = part?.budget_cents ? Math.min(100, Math.round((spent * 100) / part.budget_cents)) : null;
  const late = item.variance_days != null && item.variance_days > 0;
  const accepted = item.state_category === "in_progress" || item.state_category === "done";
  const showProgress = accepted || item.progress > 0;
  // A chi può pianificare la parte si dice anche che date e milestone mancano.
  const toPlan = accepted && item.can_plan_part;
  const showEnd = !!item.end || !!next || toPlan;
  const showMoney = money && (accepted || spent > 0 || part?.budget_cents != null);
  const risks = board.data?.risks ?? [];
  if (!showProgress && !showEnd && !showMoney && risks.length === 0) return null;
  return (
    <section
      className="grid grid-cols-1 gap-x-6 gap-y-4 sm:grid-cols-2 lg:grid-cols-4"
      aria-label={t("projects.cruscotto.head.title")}
      data-testid="parte-numeri"
    >
      {showProgress && (
        <Figure label={t("projects.cruscotto.head.progress")} hint={t(`projects.voci.source.${item.progress_source}`)}>
          <span className="tabular">{Math.round(item.progress)}%</span>
          <ProgressBar percent={item.progress} className="mt-1.5" />
        </Figure>
      )}
      {showEnd && (
        <Figure
          label={t("projects.cruscotto.head.end")}
          hint={
            late ? (
              <span className="text-flag">{t("projects.cruscotto.head.late", { days: item.variance_days! })}</span>
            ) : next ? (
              t("projects.cruscotto.head.next", { title: next.title, date: date(next.end) })
            ) : toPlan ? (
              t("projects.cruscotto.head.noNext")
            ) : undefined
          }
        >
          <span className="tabular">{item.end ? date(item.end) : t("projects.cruscotto.head.noDates")}</span>
        </Figure>
      )}
      {showMoney && part && (
        <Figure
          label={t("projects.cruscotto.head.money")}
          hint={
            part.budget_cents == null
              ? t("projects.parte.money.noBudget")
              : t("projects.cruscotto.head.ofBudget", { budget: moneyExact(part.budget_cents, parts!.currency) })
          }
        >
          <span className={`tabular ${part.budget_cents != null && spent > part.budget_cents ? "text-flag" : ""}`}>
            {moneyExact(spent, parts!.currency)}
          </span>
          {pct != null && <ProgressBar percent={pct} className="mt-1.5" />}
        </Figure>
      )}
      {risks.length > 0 && (
        <Figure label={t("projects.cruscotto.head.risks")} hint={risks[0].title}>
          <span className="tabular">{risks.length}</span>
        </Figure>
      )}
    </section>
  );
}

/** La parte nel tempo: la sua finestra, le attività e le milestone, con oggi. Solo lettura: le date si cambiano sotto. */
export function PartTimeline({
  item,
  activities,
  milestones,
}: {
  item: PlanItemView;
  activities: PlanItem[];
  milestones: PlanItem[];
}) {
  const t = useT();
  const rows = [item as PlanItem, ...activities].filter((x) => x.start && x.end);
  const marks = milestones.filter((m) => m.end);
  const all = [...rows.flatMap((x) => [day(x.start!), day(x.end!)]), ...marks.map((m) => day(m.end!))];
  if (all.length === 0) return null;
  const from = Math.min(...all);
  const to = Math.max(...all, from + DAY);
  const span = to - from;
  const at = (ms: number) => Math.max(0, Math.min(100, ((ms - from) * 100) / span));
  const now = Date.now();
  const months: { label: string; left: number }[] = [];
  const cur = new Date(from);
  cur.setUTCDate(1);
  for (let i = 0; i < 60 && cur.getTime() <= to; i++) {
    if (cur.getTime() >= from)
      months.push({
        label: cur.toLocaleDateString("it-IT", { month: "short", year: "2-digit", timeZone: "UTC" }),
        left: at(cur.getTime()),
      });
    cur.setUTCMonth(cur.getUTCMonth() + 1);
  }
  // Con molti mesi si mostra un'etichetta ogni tanti, per non sovrapporle.
  const step = Math.max(1, Math.ceil(months.length / 6));
  const track = "relative h-5 min-w-0 bg-sel/40";
  const line = "grid grid-cols-1 gap-1 py-1.5 sm:grid-cols-[minmax(0,220px)_minmax(0,1fr)] sm:items-center sm:gap-3";
  return (
    <section className="flex flex-col gap-1" aria-label={t("projects.cruscotto.time.title")} data-testid="parte-tempo">
      <SectionTitle>{t("projects.cruscotto.time.title")}</SectionTitle>
      <div className={line} aria-hidden="true">
        <span />
        <div className="relative h-4 min-w-0 overflow-hidden text-[11px] text-muted">
          {months
            .filter((_, i) => i % step === 0)
            .map((m) => (
              <span key={m.label} className="absolute top-0 whitespace-nowrap" style={{ left: `${m.left}%` }}>
                {m.label}
              </span>
            ))}
        </div>
      </div>
      <ul className="m-0 flex list-none flex-col p-0">
        {rows.map((x, i) => (
          <li key={x.id} className={`${line} border-b border-hair`}>
            {i === 0 ? (
              <span className="min-w-0 truncate font-semibold">{t("projects.cruscotto.time.part")}</span>
            ) : (
              <ItemLink itemKey={x.key} title={x.title} />
            )}
            <div className={track} title={`${date(x.start)} – ${date(x.end)}`}>
              <div
                className={`absolute top-1 h-3 ${i === 0 ? "bg-muted/30" : "bg-accent/30"}`}
                style={{ left: `${at(day(x.start!))}%`, width: `${Math.max(1, at(day(x.end!)) - at(day(x.start!)))}%` }}
              >
                <div
                  className={`h-full ${i === 0 ? "bg-fg" : "bg-accent"}`}
                  style={{ width: `${Math.max(0, Math.min(100, x.progress))}%` }}
                />
              </div>
              {now >= from && now <= to && (
                <span className="absolute top-0 h-5 w-px bg-flag" style={{ left: `${at(now)}%` }} />
              )}
              <span className="sr-only">
                {date(x.start)} – {date(x.end)}, {Math.round(x.progress)}%
              </span>
            </div>
          </li>
        ))}
        {marks.map((m) => (
          <li key={m.id} className={`${line} border-b border-hair`}>
            <ItemLink itemKey={m.key} title={m.title} />
            <div className={track} title={date(m.end)}>
              <span
                className={`absolute top-1 h-3 w-3 -translate-x-1/2 rotate-45 ${m.state_category === "done" ? "bg-muted" : "bg-accent"}`}
                style={{ left: `${at(day(m.end!))}%` }}
              />
              {now >= from && now <= to && (
                <span className="absolute top-0 h-5 w-px bg-flag" style={{ left: `${at(now)}%` }} />
              )}
              <span className="sr-only">
                {date(m.end)}, {m.state}
              </span>
            </div>
          </li>
        ))}
      </ul>
      <p className="m-0 text-[12px] text-muted">{t("projects.cruscotto.time.legend")}</p>
    </section>
  );
}

/** I conti della parte nel tempo e le ore di chi ci ha lavorato. Senza registrazioni non c'è nulla da mostrare. */
export function PartAccounts({ item }: { item: PlanItemView }) {
  const t = useT();
  const part = useQuery({ queryKey: projectKeys.part(item.id), queryFn: () => projectsApi.part(item.id) });
  const q = useQuery({ queryKey: projectKeys.partBoard(item.id), queryFn: () => projectsApi.partBoard(item.id) });
  if (q.error) return <ErrorNote error={q.error} />;
  const b = q.data;
  if (!b || !b.can_see_money) return null;
  const cur = part.data?.currency ?? "EUR";
  const cell = "border-b border-hair px-2 py-2";
  const head = "label border-b-2 border-rule px-2 py-2 text-left font-semibold text-muted";
  const total = b.people.reduce((s, p) => s + p.minutes, 0);
  return (
    <>
      {b.months.length === 0 && b.people.length === 0 && (
        <p className="m-0 max-w-3xl text-muted" data-testid="parte-conti-vuoti">
          {t("projects.cruscotto.acc.none")}
        </p>
      )}
      {b.months.length > 0 && (
        <section
          className="flex flex-col gap-2"
          aria-label={t("projects.cruscotto.acc.months")}
          data-testid="parte-mesi"
        >
          <SectionTitle>{t("projects.cruscotto.acc.months")}</SectionTitle>
          <table className="w-full max-w-xl border-collapse text-[13px]">
            <thead>
              <tr>
                <th className={head}>{t("projects.cruscotto.acc.month")}</th>
                <th className={`${head} text-right`}>{t("projects.parte.sum.actual")}</th>
                <th className={`${head} text-right`}>{t("projects.cruscotto.acc.committed")}</th>
              </tr>
            </thead>
            <tbody>
              {b.months.map((m) => (
                <tr key={m.period}>
                  <td className={cell}>
                    {new Date(m.period + "T00:00:00Z").toLocaleDateString("it-IT", {
                      month: "long",
                      year: "numeric",
                      timeZone: "UTC",
                    })}
                  </td>
                  <td className={`${cell} tabular text-right`}>{moneyExact(m.actual_cents, cur)}</td>
                  <td className={`${cell} tabular text-right`}>{moneyExact(m.committed_cents, cur)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
      {b.people.length > 0 && (
        <section
          className="flex flex-col gap-2"
          aria-label={t("projects.cruscotto.acc.people")}
          data-testid="parte-persone"
        >
          <SectionTitle>{t("projects.cruscotto.acc.people")}</SectionTitle>
          <table className="w-full max-w-xl border-collapse text-[13px]">
            <thead>
              <tr>
                <th className={head}>{t("projects.cruscotto.acc.person")}</th>
                <th className={`${head} text-right`}>{t("projects.cruscotto.acc.hours")}</th>
              </tr>
            </thead>
            <tbody>
              {b.people.map((p) => (
                <tr key={p.name}>
                  <td className={cell}>{p.name}</td>
                  <td className={`${cell} tabular text-right`}>{hours(p.minutes)}</td>
                </tr>
              ))}
              <tr>
                <td className={`${cell} font-semibold`}>{t("projects.parte.sum.total")}</td>
                <td className={`${cell} tabular text-right font-semibold`}>{hours(total)}</td>
              </tr>
            </tbody>
          </table>
        </section>
      )}
    </>
  );
}

/** I rischi della parte: chi la segue li collega qui, chi coordina li ritrova nella panoramica del progetto. */
export function PartRisks({ item }: { item: PlanItemView }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: projectKeys.partBoard(item.id), queryFn: () => projectsApi.partBoard(item.id) });
  const unlink = useMutation({
    mutationFn: (risk: string) => riskApi.unlinkRisk(risk, item.key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["plan-item-part-board"] }),
  });
  const b = q.data;
  if (!b || (b.risks.length === 0 && !b.can_link_risk)) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("projects.cruscotto.risk.title")} data-testid="parte-rischi">
      <SectionTitle>{t("projects.cruscotto.risk.title")}</SectionTitle>
      {b.risks.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {b.risks.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-hair py-1.5">
              <span className="flex min-w-0 flex-wrap items-baseline gap-x-3">
                <ItemLink itemKey={r.key} title={r.title} noAccess={r.no_access} />
                <span className="text-[12.5px] text-muted">{r.state}</span>
              </span>
              {b.can_link_risk && (
                <ConfirmStep
                  primary={false}
                  label={t("projects.manageables.risk.remove")}
                  question={t("projects.manageables.risk.removeAsk", { key: r.key, via: item.key })}
                  confirmLabel={t("projects.manageables.risk.removeYes")}
                  onConfirm={() => unlink.mutate(r.key)}
                  disabled={unlink.isPending}
                  testId={`rischio-togli-${r.key}`}
                />
              )}
            </li>
          ))}
        </ul>
      )}
      <ErrorNote error={unlink.error} />
      {b.can_link_risk && <RiskAdd refKey={item.key} />}
    </section>
  );
}

/** In testa all'elenco dei progetti: le parti che chi guarda segue. Non c'è se non ne segue nessuna. */
export function MyParts() {
  const t = useT();
  const q = useQuery({ queryKey: projectKeys.myParts, queryFn: () => projectsApi.myParts() });
  const parts = q.data?.parts ?? [];
  if (parts.length === 0) return null;
  const cur = q.data!.currency;
  return (
    <section
      className="flex flex-col gap-2 px-4 pt-5 md:px-7"
      aria-label={t("projects.cruscotto.mine.title")}
      data-testid="mie-parti"
    >
      <SectionTitle>{t("projects.cruscotto.mine.title")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("projects.cruscotto.mine.help")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {parts.map((p) => {
          const spent = p.actual_cents + p.committed_cents;
          const left = p.budget_cents == null ? null : p.budget_cents - spent;
          return (
            <li
              key={p.id}
              className="grid grid-cols-1 gap-x-5 gap-y-1 border-b border-hair py-3 md:grid-cols-[minmax(0,1.4fr)_150px_minmax(0,1fr)_minmax(0,1fr)] md:items-center"
            >
              <span className="flex min-w-0 flex-col gap-0.5">
                <ItemLink itemKey={p.key} title={p.title} />
                <Link
                  to="/e/$key"
                  params={{ key: p.project.key }}
                  className="min-w-0 truncate text-[12.5px] text-muted no-underline hover:underline"
                >
                  {p.project.key} · {p.project.title}
                </Link>
              </span>
              <span className="flex flex-col gap-1">
                <span className="text-[12.5px]">
                  {p.accepted ? (
                    p.state
                  ) : (
                    <span className="font-semibold">{t("projects.cruscotto.mine.toAccept")}</span>
                  )}
                </span>
                <ProgressBar percent={p.progress} />
              </span>
              <span className="min-w-0 text-[12.5px]">
                {p.next_milestone ? (
                  <>
                    <span className="text-muted">{t("projects.cruscotto.mine.next")} </span>
                    {p.next_milestone.title} · <span className="tabular">{date(p.next_milestone.date)}</span>
                  </>
                ) : p.end ? (
                  <>
                    <span className="text-muted">{t("projects.cruscotto.mine.end")} </span>
                    <span className="tabular">{date(p.end)}</span>
                  </>
                ) : (
                  <span className="text-muted">{t("projects.cruscotto.mine.noDates")}</span>
                )}
                {p.variance_days != null && p.variance_days > 0 && (
                  <span className="text-flag"> · {t("projects.cruscotto.head.late", { days: p.variance_days })}</span>
                )}
              </span>
              <span className="min-w-0 text-[12.5px]">
                {left != null &&
                  (left >= 0 ? (
                    <span className="tabular">
                      {t("projects.cruscotto.mine.left", { amount: moneyExact(left, cur) })}
                    </span>
                  ) : (
                    <span className="tabular text-flag">
                      {t("projects.parte.money.over", { amount: moneyExact(-left, cur) })}
                    </span>
                  ))}
                {left == null && <span className="text-muted">{t("projects.cruscotto.mine.noQuota")}</span>}
                {p.open_risks > 0 && (
                  <span>
                    {" "}
                    ·{" "}
                    {p.open_risks === 1
                      ? t("projects.cruscotto.mine.risk")
                      : t("projects.cruscotto.mine.risks", { count: p.open_risks })}
                  </span>
                )}
              </span>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
