import { SEV_NAME } from "../../api/vulnApi";
import { euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { environmentName } from "../../components/environments";
import { fmtDate } from "../../i18n/format";
import { type TodoDecision } from "../../api/todoApi";
import { CrToDecide } from "../change/CrToDecide";

export function DecisionDetails({ d }: { d: TodoDecision }) {
  const t = useT();
  const changeBox = d.change ? (
    <div className="flex flex-col gap-1 border-l-2 border-hair pl-3 text-[13px]" data-testid="decisione-change">
      {d.change.reason && (
        <p className="m-0 whitespace-pre-wrap">
          <span className="label mr-1.5 text-muted">{t("todo.change.reason")}</span>
          {d.change.reason}
        </p>
      )}
      {d.change.proposed_end && (
        <p className="m-0">
          <span className="label mr-1.5 text-muted">{t("todo.change.end")}</span>
          {d.change.current_target
            ? t("todo.change.fromTo", { from: fmtDate(d.change.current_target), to: fmtDate(d.change.proposed_end) })
            : fmtDate(d.change.proposed_end)}
        </p>
      )}
      {d.change.proposed_budget_cents != null && (
        <p className="m-0">
          <span className="label mr-1.5 text-muted">{t("todo.change.budget")}</span>
          {d.change.current_budget_cents != null
            ? t("todo.change.fromTo", {
                from: euro(d.change.current_budget_cents),
                to: euro(d.change.proposed_budget_cents),
              })
            : euro(d.change.proposed_budget_cents)}
        </p>
      )}
      {!d.change.reason && !d.change.proposed_end && d.change.proposed_budget_cents == null && (
        <p className="m-0 text-muted">{t("todo.change.none")}</p>
      )}
    </div>
  ) : null;
  return (
    <>
      {d.context && <DecisionContext c={d.context} />}
      {/* Chi decide un'eccezione vede che cosa non si correggerebbe, perché e fino a quando. */}
      {d.vuln_exception && (
        <div className="flex flex-col gap-1 border-l-2 border-hair pl-3 text-[13px]" data-testid="decisione-eccezione">
          <p className="m-0">
            <span className="font-mono font-semibold">{d.vuln_exception.code}</span>
            {" · "}
            {t("todo.exc.until", { date: fmtDate(d.vuln_exception.until) })}
            {d.vuln_exception.requested_by ? ` · ${t("todo.exc.by", { name: d.vuln_exception.requested_by })}` : ""}
          </p>
          <p className="m-0 whitespace-pre-wrap">
            <span className="label mr-1.5 text-muted">{t("todo.change.reason")}</span>
            {d.vuln_exception.reason}
          </p>
          <p className="m-0 whitespace-pre-wrap">
            <span className="label mr-1.5 text-muted">{t("todo.exc.compensating")}</span>
            {d.vuln_exception.compensating || <span className="text-muted">{t("todo.exc.noCompensating")}</span>}
          </p>
          <div className="flex flex-col gap-0.5">
            <span className="label text-muted">{t("todo.exc.findings", { count: d.vuln_exception.total })}</span>
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
              {d.vuln_exception.findings.map((f) => (
                <li key={f.id} className="min-w-0 break-words">
                  <span className="font-mono">{f.cve}</span>
                  {f.package ? ` · ${f.package}` : ""}
                  {" · "}
                  <span className={f.severity === "critical" ? "font-semibold text-danger" : ""}>
                    {SEV_NAME[f.severity] ?? f.severity}
                  </span>
                </li>
              ))}
            </ul>
            {d.vuln_exception.total > d.vuln_exception.findings.length && (
              <span className="text-[12.5px] text-muted">
                {t("todo.exc.more", { count: d.vuln_exception.total - d.vuln_exception.findings.length })}
              </span>
            )}
          </div>
        </div>
      )}
      {/* Chi decide una change request legge il motivo e che cosa cambia senza aprire il progetto. */}
      {d.approval_subject === "change_request" ? (
        <CrToDecide projectKey={d.element_key} stage={d.stage} fallback={changeBox} />
      ) : (
        changeBox
      )}
    </>
  );
}

/** Override, deroghe e cancelli: chi chiede, su quale applicazione e versione, perché e per quanto. */
function DecisionContext({ c }: { c: NonNullable<TodoDecision["context"]> }) {
  const t = useT();
  const rows: [string, string][] = [];
  if (c.application)
    rows.push([
      t("todo.ctx.application"),
      [c.application, c.environment && environmentName(c.environment), c.version].filter(Boolean).join(" · "),
    ]);
  if (c.requirement) rows.push([t("todo.ctx.requirement"), c.requirement]);
  if (c.reason) rows.push([t("todo.ctx.reason"), c.reason]);
  if (c.compensating) rows.push([t("todo.ctx.compensating"), c.compensating]);
  if (c.hours) rows.push([t("todo.ctx.duration"), t("todo.ctx.hours", { count: c.hours })]);
  if (c.until) rows.push([t("todo.ctx.until"), fmtDate(c.until)]);
  if (c.documents?.length)
    rows.push([
      t("todo.ctx.documents"),
      c.documents
        .map((x) => `${x.title}: ${x.approved ? t("todo.ctx.docApproved") : t("todo.ctx.docMissing")}`)
        .join(" · "),
    ]);
  if (c.phase)
    rows.push([
      t("todo.ctx.ifApproved"),
      c.next_phase ? t("todo.ctx.nextPhase", { phase: c.next_phase }) : t("todo.ctx.lastPhase"),
    ]);
  if (c.requested_by) rows.push([t("todo.ctx.requestedBy"), c.requested_by]);
  if (rows.length === 0) return null;
  return (
    <dl
      className="m-0 flex max-w-2xl flex-col gap-0.5 border-l-2 border-hair pl-3 text-[13px]"
      data-testid="decisione-contesto"
    >
      {rows.map(([k, v]) => (
        <div key={k} className="flex flex-wrap gap-x-2">
          <dt className="text-muted">{k}</dt>
          <dd className="m-0 [overflow-wrap:anywhere]">{v}</dd>
        </div>
      ))}
    </dl>
  );
}
