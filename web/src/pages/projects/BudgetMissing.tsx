import { Link } from "@tanstack/react-router";
import type { Overview } from "../../api/projectsApi";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { ItemLink } from "./shared";

/**
 * Al progetto manca il budget approvato: che cosa manca e chi lo prepara. Il server manda il budget nullo anche a chi non
 * lo può vedere, quindi conta `budget_visible`; a progetto concluso o annullato il budget non serve più.
 */
export function BudgetMissing({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const { numbers: n, project } = data;
  const running = project.state_category === "in_progress";
  if (!moduleOn(me, "demand") || !n.budget_visible || n.budget?.approved_cents != null) return null;
  if (!running && project.state_category !== "todo") return null;
  const versions = (n.budget?.budgets ?? []).filter((v) => v.kind !== "forecast");
  const submitted = versions.some((v) => v.status === "submitted");
  const draft = !submitted && versions.some((v) => v.status === "draft");
  return (
    <p
      role="note"
      className="m-0 flex flex-wrap items-baseline gap-x-2 border-l-[3px] border-flag bg-sel/40 px-3 py-2"
      data-testid="budget-non-approvato"
    >
      <span className="font-semibold">{t(running ? "budgetCheck.project.running" : "budgetCheck.warning")}</span>
      <span className="text-[12.5px]">
        {submitted ? (
          t("budgetCheck.project.submitted")
        ) : (
          <>
            {draft && `${t("budgetCheck.project.draft")} `}
            <WhoPrepares requests={project.requests.filter((r) => r.carries_scope)} />
          </>
        )}
      </span>
      {(perms.includes("*") || perms.includes("finance.read")) && (
        <Link
          to="/finance"
          search={{ tab: "budget", request: refKey }}
          className="text-[12.5px] font-semibold text-accent underline"
        >
          {t("remedy.budget")}
        </Link>
      )}
    </p>
  );
}

/** Il budget si scrive nella richiesta da cui nasce il progetto; senza richiesta lo scrive chi segue la finanza. */
function WhoPrepares({ requests }: { requests: Overview["project"]["requests"] }) {
  const t = useT();
  if (requests.length === 0) return t("budgetCheck.project.byFinance");
  const readable = requests.filter((r) => !r.restricted);
  if (readable.length === 0) return t("budgetCheck.project.byHiddenRequest");
  return (
    <Trans
      k="budgetCheck.project.byRequest"
      slots={{
        requests: readable.map((r, i) => (
          <span key={r.id}>
            {i > 0 && ", "}
            <ItemLink itemKey={r.key} />
          </span>
        )),
      }}
    />
  );
}
