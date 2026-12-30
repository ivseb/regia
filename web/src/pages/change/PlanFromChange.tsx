import { Pages } from "../../components/Pages";
// Pianificare dal change (docs/releases.md, «Pianificare dal change»): sulla scheda del change (CHG-n) chi ha il
// ruolo Release manager pianifica il rilascio con il change già scritto e le applicazioni del change proposte.
// Sotto, i rilasci già pianificati o arrivati per quel change (server: devsecops/plans.go, change/create.go).
import { environmentName } from "../../components/environments";
import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { releasesApi, type ReleaseRow, type ReleaseStatus } from "../../api/releasesApi";
import type { ChangeView } from "../../api/changeApi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { ManualNote } from "../devsecops/PlannedRelease";

const STATUS_TEXT: Record<ReleaseStatus, Key> = {
  planned: "releases.manage.stato.planned",
  published: "environments.pubblicata.stato",
  released: "releases.manage.stato.released",
  production: "releases.manage.stato.production",
  cancelled: "releases.manage.stato.cancelled",
};

/**
 * «Rilasci collegati»: i rilasci del change (pianificati o arrivati), le installazioni che non hanno una riga loro
 * e «Pianifica il rilascio». Senza rilasci resta solo il pulsante, a chi pianifica; la certificazione si apre dal
 * primo rilascio, perché prima non ha niente da certificare.
 */
export function ChangeReleasePlans({ c }: { c: ChangeView }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState(0);
  const filter = { change: c.number, exact: "1", limit: 25, offset: page * 25 };
  const q = useQuery({ queryKey: ["releases", filter], queryFn: () => releasesApi.list(filter) });
  const rows = (q.data?.items ?? []).filter(
    (r) => r.change_number?.toUpperCase() === c.number.toUpperCase() || r.request_key === c.number,
  );
  // Un'installazione può non avere la sua riga: la versione è pubblicata senza ambiente, o il rilascio è di un altro change.
  const installed =
    q.data && page === 0
      ? c.releases.filter(
          (d) =>
            !rows.some(
              (r) =>
                r.version.toLowerCase() === d.version.toLowerCase() &&
                r.environment.toLowerCase() === d.environment.toLowerCase(),
            ),
        )
      : [];
  const some = rows.length > 0 || installed.length > 0 || page > 0;
  if (!some && !c.can_plan_release && q.error == null) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("change.releases")} data-testid="change-rilasci-pianificati">
      <SectionTitle>{t("change.releases")}</SectionTitle>
      {c.can_plan_release && !open && (
        <button
          type="button"
          className="btn btn-primary self-start py-1 text-[12.5px]"
          onClick={() => setOpen(true)}
          data-testid="pianifica-dal-change"
        >
          {t("change.plan.open")}
        </button>
      )}
      <Pages page={page} change={setPage} more={!!q.data?.truncated} busy={q.isFetching} />
      {q.error != null && <ErrorNote error={q.error} />}
      {(rows.length > 0 || installed.length > 0) && (
        <ul className="m-0 flex list-none flex-col p-0 text-[13px]">
          {rows.map((r) => (
            <PlanRow key={r.kind + r.id} r={r} />
          ))}
          {installed.map((d, i) => (
            <li
              key={`installed-${i}`}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5"
              data-testid="change-installazione"
            >
              <span className="font-mono tabular">{d.version}</span>
              <span>{d.service}</span>
              <span className={d.production ? "font-semibold" : "text-muted"}>{environmentName(d.environment)}</span>
              <span className="tabular text-muted">{date(d.at)}</span>
            </li>
          ))}
        </ul>
      )}
      {open && q.data && <PlanFromChange c={c} environments={q.data.environments} onClose={() => setOpen(false)} />}
      {some && (
        <Link
          to="/change/$number/certification"
          params={{ number: c.number }}
          className="touch-44 max-md:inline-flex max-md:items-center self-start text-[13px] text-accent underline"
          data-testid="change-certification-link"
        >
          {t("change.openCertification")}
        </Link>
      )}
    </section>
  );
}

function PlanRow({ r }: { r: ReleaseRow }) {
  const t = useT();
  return (
    <li
      className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5"
      data-testid="change-rilascio"
    >
      <Link to="/releases/$id" params={{ id: r.id }} className="font-mono tabular">
        {r.version}
      </Link>
      <span>{r.application || r.space || r.service}</span>
      <span className={r.production ? "font-semibold" : "text-muted"}>
        {r.environment ? environmentName(r.environment) : "—"}
      </span>
      <span className={r.status === "planned" ? "text-accent" : "text-muted"}>{t(STATUS_TEXT[r.status])}</span>
      <span className="tabular text-muted">
        {r.at ? date(r.at) : r.planned_for ? t("releases.manage.previsto", { data: date(r.planned_for) }) : ""}
      </span>
      {r.manual && (
        <ManualNote m={r.manual} className="basis-full text-[12px] text-flag" testId="change-rilascio-a-mano" />
      )}
    </li>
  );
}

const ALTRA = "__altra__";

/** Il modulo: il change è già scritto, le applicazioni del change sono proposte (o se ne cerca un'altra). */
function PlanFromChange({ c, environments, onClose }: { c: ChangeView; environments: string[]; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const apps = c.applications ?? [];
  const [choice, setChoice] = useState(apps.length > 0 ? apps[0].key : ALTRA);
  const [other, setOther] = useState("");
  const [version, setVersion] = useState("");
  const [day, setDay] = useState("");
  const [env, setEnv] = useState("");
  const app = choice === ALTRA ? other : choice;
  const plan = useMutation({
    mutationFn: () =>
      releasesApi.plan({
        version: version.trim(),
        application: app,
        change: c.number,
        planned_for: day || undefined,
        environment: env || undefined,
      }),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ["releases"] });
      for (const key of ["change", "change-calendar", "change-register", "inbox", "cab-file"])
        void qc.invalidateQueries({ queryKey: [key] });
      void navigate({ to: "/releases/$id", params: { id: res.plan?.id ?? res.release.id } });
    },
  });
  return (
    <form
      className="grid grid-cols-1 gap-3 border border-hair p-3 sm:grid-cols-2"
      data-testid="form-pianifica-dal-change"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        plan.mutate();
      }}
    >
      {c.scope?.revision && !c.scope.review && (c.authorization || c.state === "In autorizzazione") ? (
        <p className="m-0 text-flag text-sm sm:col-span-2">{t("scale.scope.warn")}</p>
      ) : null}
      <p className="m-0 text-[12.5px] text-muted sm:col-span-2">{t("change.plan.aiuto", { numero: c.number })}</p>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.manage.piano.applicazione")}</span>
        <Select
          className="field"
          value={choice}
          onChange={(e) => setChoice(e.target.value)}
          data-testid="pianifica-applicazione"
        >
          {apps.map((a) => (
            <option key={a.key} value={a.key}>
              {a.title}
              {a.code ? ` · ${a.code}` : ""}
            </option>
          ))}
          <option value={ALTRA}>{t("change.plan.altra")}</option>
        </Select>
      </label>
      {choice === ALTRA ? (
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("change.plan.cerca")}</span>
          <EntitySelect
            kind="application"
            value={other}
            onChange={setOther}
            placeholder={t("releases.manage.piano.search_application")}
          />
        </label>
      ) : (
        <span className="hidden sm:block" />
      )}
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.manage.piano.versione")}</span>
        <input
          className="field"
          required
          maxLength={200}
          value={version}
          onChange={(e) => setVersion(e.target.value)}
          placeholder={t("releases.manage.piano.version_example")}
          data-testid="pianifica-versione"
        />
      </label>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.manage.piano.data")}</span>
        <input
          className="field"
          type="date"
          value={day}
          onChange={(e) => setDay(e.target.value)}
          data-testid="pianifica-data"
        />
      </label>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.manage.piano.ambiente")}</span>
        <Select className="field" value={env} onChange={(e) => setEnv(e.target.value)}>
          <option value="">{t("releases.manage.piano.production_environment")}</option>
          {environments.map((e) => (
            <option key={e} value={e}>
              {environmentName(e)}
            </option>
          ))}
        </Select>
      </label>
      <div className="flex flex-wrap items-end gap-2 sm:col-span-2">
        <button
          className="btn btn-primary"
          disabled={plan.isPending || !version.trim() || !app}
          data-testid="conferma-pianifica-dal-change"
        >
          {plan.isPending ? t("releases.manage.piano.in_progress") : t("releases.manage.piano.conferma")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("selectors.annulla")}
        </button>
      </div>
      <div className="sm:col-span-2">
        <ErrorNote error={plan.error} />
      </div>
    </form>
  );
}
