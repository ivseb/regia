// La parte del progetto: il work package come strumento di chi lo segue (internal/modules/projects/plan/part.go).
// Nella pagina del work package: chi segue la parte (con la nomina, per chi può nominare), i conti (stima di costo,
// quota di budget, consumato) e le milestone della parte. Nella scheda del progetto: il quadro delle parti con le somme.
// Chi può cosa lo dice il server: can_plan (pianifica la parte), can_assign (assegna le quote), can_see_money.
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect } from "../../components/select";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { useT } from "../../i18n/react";
import { ItemLink } from "./shared";
import { QuotaError } from "./UnlockedBudget";
import {
  projectKeys,
  projectsApi,
  type Part,
  type Parts,
  type PlanItem,
  type PlanItemView,
} from "../../api/projectsApi";
import { roleKeys, rolesApi } from "../../api/rolesApi";

type Run = (fn: () => Promise<unknown>) => Promise<void>;

/** Importo in euro interi che si salva uscendo dal campo (o con Invio); vuoto = svuota. */
function EuroField({
  label,
  cents,
  disabled,
  onSave,
}: {
  label: string;
  cents: number | null;
  disabled: boolean;
  onSave: (cents: number | null) => void;
}) {
  const shown = cents == null ? "" : String(Math.round(cents / 100));
  const [text, setText] = useState(shown);
  useEffect(() => setText(shown), [shown]);
  const commit = () => {
    const n = text.trim() === "" ? null : Number(text.replace(",", "."));
    if (n != null && (!Number.isFinite(n) || n < 0)) return setText(shown);
    const next = n == null ? null : Math.round(n * 100);
    if (next !== cents) onSave(next);
  };
  return (
    <input
      type="number"
      inputMode="decimal"
      min={0}
      step="any"
      className="field tabular w-36"
      aria-label={label}
      disabled={disabled}
      value={text}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
    />
  );
}

function Line({ label, help, children }: { label: string; help?: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-1 border-b border-hair py-2.5 sm:grid-cols-[170px_minmax(0,1fr)] sm:items-center sm:gap-3">
      <span className="text-[12.5px] text-muted">
        {label}
        {help && <span className="block text-[12px]">{help}</span>}
      </span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

/** Nella pagina del work package: chi segue la parte, i suoi conti, le sue milestone. */
export function PartPanel({
  item,
  milestones,
  busy,
  run,
  show = ["chi", "conti", "milestone"],
}: {
  item: PlanItemView;
  milestones: PlanItem[];
  busy: boolean;
  run: Run;
  show?: ("chi" | "conti" | "milestone")[];
}) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: projectKeys.part(item.id), queryFn: () => projectsApi.part(item.id) });
  const roles = useQuery({ queryKey: roleKeys.of(item.key), queryFn: () => rolesApi.roles(item.key) });
  // L'errore della quota (oltre il budget approvato o oltre lo sbloccato) si legge accanto al campo.
  const [quotaErr, setQuotaErr] = useState<unknown>(null);
  if (q.error) return <ErrorNote error={q.error} />;
  const parts = q.data;
  const part = parts?.parts[0];
  if (!parts || !part) return null;
  const again = async () => {
    await Promise.all([
      qc.invalidateQueries({ queryKey: projectKeys.part(item.id) }),
      qc.invalidateQueries({ queryKey: projectKeys.parts(item.project.key) }),
      qc.invalidateQueries({ queryKey: roleKeys.of(item.key) }),
    ]);
  };
  const act = (fn: () => Promise<unknown>) =>
    run(async () => {
      await fn();
      await again();
    });
  const slot = (key: string) => roles.data?.roles.find((r) => r.key === key);
  const cur = parts.currency;
  const money = part.can_plan || parts.can_see_money;
  const left = part.budget_cents == null ? null : part.budget_cents - part.actual_cents - part.committed_cents;
  return (
    <>
      {show.includes("chi") && (
        <section className="flex flex-col" aria-label={t("projects.parte.who.title")} data-testid="parte-chi">
          <SectionTitle>{t("projects.parte.who.title")}</SectionTitle>
          <p className="m-0 mb-1 max-w-3xl text-[12.5px] text-muted">
            {part.accepted ? t("projects.parte.who.can") : t("projects.parte.who.toAccept")}
          </p>
          {part.roles.map((r) => {
            const s = slot(r.key);
            return (
              <Line key={r.key} label={r.name}>
                <span className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
                  <span>{r.holders.length > 0 ? r.holders.join(", ") : t("projects.parte.who.none")}</span>
                  {s?.can_edit && (
                    <EntitySelect
                      kind="member"
                      className="field w-full sm:w-64"
                      aria-label={t("projects.parte.who.appoint", { role: r.name })}
                      placeholder={t("projects.parte.who.appoint", { role: r.name })}
                      disabled={busy}
                      value=""
                      onChange={(v) => v && act(() => rolesApi.set(item.key, r.key, { member_id: v }))}
                    />
                  )}
                </span>
              </Line>
            );
          })}
          {part.accepted &&
            part.roles
              .filter((r) => r.holders.length === 0 && slot(r.key)?.can_edit)
              .map((r) => (
                <p
                  key={r.key}
                  className="m-0 mt-2 max-w-3xl border-l-[3px] border-accent bg-sel/40 px-3 py-2"
                  role="status"
                  data-testid="parte-da-nominare"
                >
                  {t("projects.cruscotto.next.appoint", { role: r.name })}
                </p>
              ))}
        </section>
      )}

      {show.includes("conti") && money && (
        <section className="flex flex-col" aria-label={t("projects.parte.money.title")} data-testid="parte-conti">
          <SectionTitle>{t("projects.parte.money.title")}</SectionTitle>
          <Line label={t("projects.parte.money.estimate")} help={t("projects.parte.money.estimateHelp")}>
            <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
              {part.can_plan ? (
                <>
                  <EuroField
                    label={t("projects.parte.money.estimate")}
                    cents={part.estimate_cost_cents}
                    disabled={busy}
                    onSave={(c) =>
                      act(() =>
                        projectsApi.setPart(
                          item.id,
                          c == null ? { clear: ["estimate_cost_cents"] } : { estimate_cost_cents: c },
                        ),
                      )
                    }
                  />
                  <span className="text-muted">{t("projects.parte.money.unit")}</span>
                </>
              ) : (
                <span className="tabular">{moneyExact(part.estimate_cost_cents, cur)}</span>
              )}
              {part.estimate_from_area && (
                <span className="text-[12px] text-muted">{t("projects.parte.money.fromArea")}</span>
              )}
            </span>
          </Line>
          <Line
            label={t("projects.parte.money.budget")}
            help={
              parts.unlocked_cents != null ? t("projects.tranche.budgetHelp") : t("projects.parte.money.budgetHelp")
            }
          >
            {parts.can_assign ? (
              <>
                <span className="flex items-center gap-2">
                  <EuroField
                    label={t("projects.parte.money.budget")}
                    cents={part.budget_cents}
                    disabled={busy}
                    onSave={(c) => {
                      setQuotaErr(null);
                      return act(() =>
                        projectsApi
                          .setPart(item.id, c == null ? { clear: ["budget_cents"] } : { budget_cents: c })
                          .catch(setQuotaErr),
                      );
                    }}
                  />
                  <span className="text-muted">{t("projects.parte.money.unit")}</span>
                </span>
                <QuotaError error={quotaErr} />
              </>
            ) : (
              <span className="tabular">
                {part.budget_cents == null ? t("projects.parte.money.noBudget") : moneyExact(part.budget_cents, cur)}
              </span>
            )}
          </Line>
          <Line label={t("projects.parte.money.actual")}>
            <span className="tabular">
              {moneyExact(part.actual_cents, cur)}
              {part.committed_cents > 0 && (
                <span className="text-muted">
                  {" "}
                  · {t("projects.parte.money.committed", { amount: moneyExact(part.committed_cents, cur) })}
                </span>
              )}
            </span>
          </Line>
          {left != null && (
            <Line label={t("projects.parte.money.left")}>
              {left >= 0 ? (
                <span className="tabular">{moneyExact(left, cur)}</span>
              ) : (
                <span className="tabular text-flag">
                  {t("projects.parte.money.over", { amount: moneyExact(-left, cur) })}
                </span>
              )}
            </Line>
          )}
        </section>
      )}

      {show.includes("milestone") && (
        <section
          className="flex flex-col gap-2"
          aria-label={t("projects.parte.ms.title")}
          data-testid="parte-milestone"
        >
          <SectionTitle>{t("projects.parte.ms.title")}</SectionTitle>
          {milestones.length === 0 && <p className="m-0 max-w-3xl text-muted">{t("projects.parte.ms.none")}</p>}
          {milestones.length > 0 && (
            <ul className="m-0 flex list-none flex-col p-0">
              {milestones.map((m) => (
                <li
                  key={m.id}
                  className="grid grid-cols-1 gap-1 border-b border-hair py-2 sm:grid-cols-[minmax(0,1fr)_120px_120px] sm:items-center sm:gap-4"
                >
                  <ItemLink itemKey={m.key} title={m.title} />
                  <span className="tabular text-[12.5px]">{m.end ? date(m.end) : "—"}</span>
                  <span className="text-[12.5px] text-muted">{m.state}</span>
                </li>
              ))}
            </ul>
          )}
          {item.can_plan_part && (
            <AddMilestone
              busy={busy}
              onAdd={(title, day) =>
                act(() =>
                  projectsApi.createItem(item.project.key, { kind: "milestone", parent_id: item.id, title, date: day }),
                )
              }
            />
          )}
        </section>
      )}
    </>
  );
}

function AddMilestone({ busy, onAdd }: { busy: boolean; onAdd: (title: string, day: string) => void }) {
  const t = useT();
  const [title, setTitle] = useState("");
  const [day, setDay] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!title.trim() || !day) return;
    onAdd(title.trim(), day);
    setTitle("");
    setDay("");
  };
  return (
    <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
      <label className="flex min-w-0 flex-1 flex-col gap-1 sm:max-w-sm">
        <span className="text-[12.5px] text-muted">{t("projects.parte.ms.name")}</span>
        <input className="field" value={title} maxLength={500} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="text-[12.5px] text-muted">{t("projects.parte.ms.date")}</span>
        <input type="date" className="field w-44" value={day} onChange={(e) => setDay(e.target.value)} />
      </label>
      <button className="btn touch-44" disabled={busy || !title.trim() || !day}>
        {t("projects.parte.ms.add")}
      </button>
    </form>
  );
}

/** Chi segue la parte, in una riga: i nominati; se nessuno, il team. */
function whoFollows(p: Part, t: ReturnType<typeof useT>): string {
  const names = [...new Set(p.roles.flatMap((r) => r.holders))];
  if (names.length > 0) return names.join(", ");
  return p.team ? t("projects.parte.sum.teamOnly", { team: p.team }) : t("projects.parte.who.none");
}

/** Nella scheda dei work package del progetto: il quadro delle parti con stime, quote e consumato. */
export function PartsSummary({ refKey }: { refKey: string }) {
  const t = useT();
  const q = useQuery({ queryKey: projectKeys.parts(refKey), queryFn: () => projectsApi.parts(refKey) });
  const parts: Parts | undefined = q.data;
  if (q.error) return <ErrorNote error={q.error} />;
  if (!parts || parts.parts.length === 0) return null;
  const cur = parts.currency;
  const m = (c: number | null) => (c == null ? "—" : moneyExact(c, cur));
  // Gli importi di una parte li vede anche chi la segue: le colonne ci sono se ne vede almeno una.
  const cols = parts.can_see_money || parts.parts.some((p) => p.can_plan);
  const sees = (p: Part) => parts.can_see_money || p.can_plan;
  // La priorità per il business viene dall'ordine delle aree toccate: la colonna c'è se almeno una parte ne ha una.
  const prio = parts.parts.some((p) => p.priority != null);
  // Con una priorità le parti si leggono in quell'ordine (quelle senza in coda, nell'ordine del piano).
  const rows = prio
    ? parts.parts
        .map((p, i) => ({ p, i }))
        .sort((x, y) => (x.p.priority ?? Infinity) - (y.p.priority ?? Infinity) || x.i - y.i)
        .map((x) => x.p)
    : parts.parts;
  const cell = "border-b border-hair px-2 py-2 align-top";
  const head = "label border-b-2 border-rule px-2 py-2 text-left font-semibold text-muted";
  return (
    <section className="flex flex-col gap-2" aria-label={t("projects.parte.sum.title")} data-testid="parti-conti">
      <SectionTitle>{t("projects.parte.sum.title")}</SectionTitle>
      {parts.to_accept > 0 && (
        <p className="m-0 max-w-3xl border-l-[3px] border-accent bg-sel/40 px-3 py-2" role="status">
          {t(parts.started ? "projects.parte.sum.toAcceptStarted" : "projects.parte.sum.toAccept", {
            count: parts.to_accept,
          })}
        </p>
      )}
      {parts.can_see_money && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">
          {parts.approved_cents != null && parts.unlocked_cents != null
            ? t("projects.tranche.sumUnlocked", {
                assigned: moneyExact(parts.budget_cents, cur),
                unlocked: moneyExact(parts.unlocked_cents, cur),
                approved: moneyExact(parts.approved_cents, cur),
              })
            : parts.approved_cents != null
              ? t("projects.parte.sum.assigned", {
                  assigned: moneyExact(parts.budget_cents, cur),
                  approved: moneyExact(parts.approved_cents, cur),
                })
              : t("projects.parte.sum.assignedNoBudget", { assigned: moneyExact(parts.budget_cents, cur) })}
        </p>
      )}
      <div className="hidden min-w-0 overflow-x-auto md:block">
        <table className="w-full border-collapse text-[13px]" aria-label={t("projects.parte.sum.title")}>
          <thead>
            <tr>
              {prio && <th className={head}>{t("projects.priorita.col")}</th>}
              <th className={head}>{t("projects.parte.sum.part")}</th>
              <th className={head}>{t("projects.parte.sum.who")}</th>
              <th className={head}>{t("projects.parte.sum.accepted")}</th>
              {cols && <th className={`${head} text-right`}>{t("projects.parte.sum.estimate")}</th>}
              {cols && <th className={`${head} text-right`}>{t("projects.parte.sum.budget")}</th>}
              {cols && <th className={`${head} text-right`}>{t("projects.parte.sum.actual")}</th>}
            </tr>
          </thead>
          <tbody>
            {rows.map((p) => (
              <tr key={p.id}>
                {prio && (
                  <td className={`${cell} tabular`} data-testid="parte-priorita">
                    {p.priority ?? "—"}
                  </td>
                )}
                <td className={`${cell} min-w-[180px]`}>
                  <ItemLink itemKey={p.key} title={p.title} />
                </td>
                <td className={cell}>{whoFollows(p, t)}</td>
                <td className={cell}>{p.accepted ? t("projects.parte.sum.yes") : t("projects.parte.sum.no")}</td>
                {cols && <td className={`${cell} tabular text-right`}>{m(p.estimate_cost_cents)}</td>}
                {cols && <td className={`${cell} tabular text-right`}>{m(p.budget_cents)}</td>}
                {cols && <td className={`${cell} tabular text-right`}>{sees(p) ? m(p.actual_cents) : "—"}</td>}
              </tr>
            ))}
            {parts.can_see_money && (
              <tr>
                <td className={`${cell} font-semibold`} colSpan={prio ? 4 : 3}>
                  {t("projects.parte.sum.total")}
                </td>
                <td className={`${cell} tabular text-right font-semibold`}>{m(parts.estimate_cents)}</td>
                <td className={`${cell} tabular text-right font-semibold`}>{m(parts.budget_cents)}</td>
                <td className={`${cell} tabular text-right font-semibold`}>{m(parts.actual_cents)}</td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <ul className="m-0 flex list-none flex-col p-0 md:hidden" aria-label={t("projects.parte.sum.title")}>
        {rows.map((p) => (
          <li key={p.id} className="flex flex-col gap-1 border-b border-hair py-3">
            <ItemLink itemKey={p.key} title={p.title} />
            <span className="text-[12.5px] text-muted">
              {whoFollows(p, t)} · {t("projects.parte.sum.accepted")}:{" "}
              {p.accepted ? t("projects.parte.sum.yes") : t("projects.parte.sum.no")}
            </span>
            {p.priority != null && (
              <span className="text-[12.5px] text-muted" data-testid="parte-priorita">
                {t("projects.priorita.inline", { n: p.priority })}
              </span>
            )}
            {sees(p) && (
              <span className="tabular text-[12.5px]">
                {t("projects.parte.sum.estimate")} {m(p.estimate_cost_cents)} · {t("projects.parte.sum.budget")}{" "}
                {m(p.budget_cents)} · {t("projects.parte.sum.actual")} {m(p.actual_cents)}
              </span>
            )}
          </li>
        ))}
        {parts.can_see_money && (
          <li className="flex flex-col gap-1 py-3">
            <span className="font-semibold">{t("projects.parte.sum.total")}</span>
            <span className="tabular text-[12.5px]">
              {t("projects.parte.sum.estimate")} {m(parts.estimate_cents)} · {t("projects.parte.sum.budget")}{" "}
              {m(parts.budget_cents)} · {t("projects.parte.sum.actual")} {m(parts.actual_cents)}
            </span>
          </li>
        )}
      </ul>
    </section>
  );
}
