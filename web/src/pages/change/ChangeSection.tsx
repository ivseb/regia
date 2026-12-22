// Scheda «Change» nella pagina dell'elemento di tipo change (docs/change.md): finestra, autorizzazione,
// rilasci collegati, verifiche dopo il rilascio e consegna all'esercizio.
import { useMe } from "../../shell";
import { pathOn } from "../../modules";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { changeApi, type ChangeOutcome, type ChangeVerification } from "../../api/changeApi";
import { ChangeReleasePlans } from "./PlanFromChange";
import { WindowAndPlan } from "./WindowAndPlan";
import { ChangeApplications } from "./ChangeApplications";
import { environmentName } from "../../components/environments";
import { SupplierReports } from "../suppliers/Assignments";

const OUTCOMES: ChangeOutcome[] = ["todo", "ok", "ko", "not_applicable"];

export function ChangeSection({ refKey }: { refKey: string }) {
  const t = useT();
  const me = useMe();
  const v = useQuery({ queryKey: ["change", refKey], queryFn: () => changeApi.view(refKey) });
  if (v.isPending) return <Loading />;
  if (v.error) return <ErrorNote error={v.error} />;
  const c = v.data;
  return (
    <div className="flex flex-col gap-5" data-testid="change-section">
      {pathOn(me.data, "/change/cab") && (
        <Link
          to="/change/cab/dossier/$ref"
          params={{ ref: c.key }}
          className="btn self-start no-underline"
          data-testid="change-cab-file"
        >
          {t("releases.desk.file")}
        </Link>
      )}
      <section className="flex flex-col gap-2" aria-label={t("change.facts")}>
        <SectionTitle>{t("change.facts")}</SectionTitle>
        {/* un numero che non è la chiave di Regia l'ha scritto una persona o è di un altro sistema. */}
        {c.external_number && (
          <p
            className="m-0 max-w-3xl border-l-2 border-hair pl-3 text-[12.5px] text-muted"
            data-testid="change-numero-esterno"
          >
            {t("change.externalNumber", { number: c.number, key: c.key })}
          </p>
        )}
        <dl className="m-0 grid grid-cols-[10rem_minmax(0,1fr)] gap-x-3 gap-y-1 text-[13px]">
          <dt className="text-muted">{t("change.number")}</dt>
          <dd className="m-0 font-mono">{c.number}</dd>
          {c.class && (
            <>
              <dt className="text-muted">{t("change.class")}</dt>
              <dd className="m-0">{c.class}</dd>
            </>
          )}
          {c.risk && (
            <>
              <dt className="text-muted">{t("change.risk")}</dt>
              <dd className="m-0">{c.risk}</dd>
            </>
          )}
          {c.window_start && (
            <>
              <dt className="text-muted">{t("change.window")}</dt>
              <dd className="m-0">
                {fmtDateTime(c.window_start)}
                {c.window_end ? ` – ${fmtDateTime(c.window_end)}` : ""}
              </dd>
            </>
          )}
          {c.rollback && (
            <>
              <dt className="text-muted">{t("change.rollbackPlan")}</dt>
              <dd className="m-0 whitespace-pre-wrap [overflow-wrap:anywhere]">{c.rollback}</dd>
            </>
          )}
          {c.observation_until && (
            <>
              <dt className="text-muted">{t("change.observation")}</dt>
              <dd className="m-0">{t("change.observationUntil", { date: date(c.observation_until) })}</dd>
            </>
          )}
          {c.outcome && (
            <>
              <dt className="text-muted">{t("change.outcome")}</dt>
              <dd className="m-0">{c.outcome}</dd>
            </>
          )}
        </dl>
      </section>

      <ChangeApplications c={c} refKey={refKey} />

      <WindowAndPlan c={c} refKey={refKey} />

      <section className="flex flex-col gap-2" aria-label={t("change.authorization")}>
        <SectionTitle>{t("change.authorization")}</SectionTitle>
        {c.authorization ? (
          <p className="m-0 text-[13px]" data-testid="change-authorization">
            {t("change.authorizedVia", { via: c.authorization.via_text })}
            {c.authorization.by ? ` · ${c.authorization.by}` : ""}
            {c.authorization.at ? ` · ${date(c.authorization.at)}` : ""}
          </p>
        ) : (
          <p className="m-0 text-[13px] text-muted">{t("change.notAuthorized")}</p>
        )}
        {c.conditions.some((x) => x.status === "open") && (
          <ul className="m-0 pl-5 text-[13px]">
            {c.conditions
              .filter((x) => x.status === "open")
              .map((x, i) => (
                <li key={i}>{t("change.openCondition", { text: x.text })}</li>
              ))}
          </ul>
        )}
      </section>

      {pathOn(me.data, "/releases") && (
        <section className="flex flex-col gap-2" aria-label={t("change.releases")}>
          <SectionTitle>{t("change.releases")}</SectionTitle>
          {c.releases.length === 0 ? (
            <p className="m-0 text-[13px] text-muted">{t("change.noReleases")}</p>
          ) : (
            <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
              {c.releases.map((r, i) => (
                <li key={i}>
                  {r.service} {r.version} · {environmentName(r.environment)}
                  {/* «production · produzione» era un doppione: l'etichetta serve solo se il nome non lo dice già. */}
                  {r.production && !/^(prod|production|produzione)$/i.test(r.environment)
                    ? ` · ${t("change.production")}`
                    : ""}{" "}
                  · {date(r.at)}
                </li>
              ))}
            </ul>
          )}
          <ChangeReleasePlans c={c} />
          <Link
            to="/change/$number/certification"
            params={{ number: c.number }}
            className="touch-44 max-md:inline-flex max-md:items-center self-start text-[13px] text-accent underline"
            data-testid="change-certification-link"
          >
            {t("change.openCertification")}
          </Link>
        </section>
      )}

      <Checks refKey={refKey} />
      {pathOn(me.data, "/security/test") &&
        me.data?.active_tenant?.permissions.some((p) => ["*", "tenant.admin", "devsecops.vuln"].includes(p)) && (
          <SupplierReports change={c.key} />
        )}
    </div>
  );
}

function Checks({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["change", refKey], queryFn: () => changeApi.view(refKey) });
  const checks = q.data?.checks;
  const [rows, setRows] = useState<ChangeVerification[]>([]);
  const [newItem, setNewItem] = useState("");
  const [removing, setRemoving] = useState<string | null>(null);
  useEffect(() => setRows(checks?.items ?? []), [checks]);
  const m = useMutation({
    mutationFn: (r: ChangeVerification) =>
      changeApi.saveVerifications(refKey, [{ id: r.id, outcome: r.outcome, note: r.note }]),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["change", refKey] });
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
    },
  });
  const add = useMutation({
    mutationFn: (item: string) => changeApi.saveVerifications(refKey, [{ item }]),
    onSuccess: () => {
      setNewItem("");
      void qc.invalidateQueries({ queryKey: ["change", refKey] });
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
    },
  });
  const remove = useMutation({
    mutationFn: (id: string) => changeApi.saveVerifications(refKey, [{ id, remove: true }]),
    onSuccess: () => {
      setRemoving(null);
      void qc.invalidateQueries({ queryKey: ["change", refKey] });
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
    },
  });
  if (!checks || (checks.items.length === 0 && !checks.can_edit))
    return (
      <section className="flex flex-col gap-2" aria-label={t("change.checks")}>
        <SectionTitle>{t("change.checks")}</SectionTitle>
        <p className="m-0 text-[13px] text-muted">{t("change.checksLater")}</p>
      </section>
    );
  const set = (id: string, patch: Partial<ChangeVerification>) =>
    setRows((rs) => rs.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  return (
    <section className="flex flex-col gap-2" aria-label={t("change.checks")} data-testid="change-checks">
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted">
            {t("change.checksSummary", { open: checks.open, failed: checks.failed })}
          </span>
        }
      >
        {t("change.checks")}
      </SectionTitle>
      {/* consegnato o chiuso con verifiche rimaste senza esito (il cancello le chiede chiuse: solo un'eccezione d'ufficio le salta). */}
      {checks.open > 0 && checks.delivered && (
        <p className="m-0 border-l-2 border-flag pl-3 text-[13px]" data-testid="change-verifiche-vuote">
          {t("change.checksHandedOver", { count: checks.open, state: checks.state })}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col gap-2 p-0">
        {rows.map((r) => (
          <li key={r.id} className="flex flex-col gap-1 border border-rule p-2" data-testid="change-check">
            <span className="text-[13px]">{r.item}</span>
            <div className="flex flex-wrap items-center gap-2">
              <Select
                className="field w-auto"
                aria-label={t("change.checkOutcome", { item: r.item })}
                disabled={!checks.can_edit}
                value={r.outcome}
                onChange={(e) => set(r.id, { outcome: e.target.value as ChangeOutcome })}
              >
                {OUTCOMES.map((o) => (
                  <option key={o} value={o}>
                    {t(`change.outcome.${o}`)}
                  </option>
                ))}
              </Select>
              <input
                className="field min-w-[12rem] flex-1"
                aria-label={t("change.checkNote", { item: r.item })}
                disabled={!checks.can_edit}
                value={r.note}
                maxLength={2000}
                onChange={(e) => set(r.id, { note: e.target.value })}
              />
              {checks.can_edit && (
                <button type="button" className="btn touch-44" disabled={m.isPending} onClick={() => m.mutate(r)}>
                  {t("change.checkSave")}
                </button>
              )}
              {checks.can_edit && r.outcome === "todo" && removing !== r.id && (
                <button
                  type="button"
                  className="touch-44 text-[12.5px] text-muted underline"
                  aria-label={t("change.checks.dropSpacing", { item: r.item })}
                  onClick={() => setRemoving(r.id)}
                >
                  {t("change.checks.drop")}
                </button>
              )}
            </div>
            {removing === r.id && (
              <div
                role="alertdialog"
                aria-labelledby={`togli-verifica-${r.id}`}
                className="flex flex-col gap-2 border-l-[3px] border-flag pl-3"
                data-testid="conferma-togli-verifica"
              >
                <p id={`togli-verifica-${r.id}`} className="m-0 font-semibold">
                  {t("change.checks.confirmTitle", { item: r.item })}
                </p>
                <p className="m-0 text-[13px] text-muted">{t("change.checks.confirmText")}</p>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    className="btn btn-primary touch-44"
                    disabled={remove.isPending}
                    onClick={() => remove.mutate(r.id)}
                  >
                    {t("change.checks.confirmYes")}
                  </button>
                  <button type="button" className="btn touch-44" onClick={() => setRemoving(null)}>
                    {t("change.checks.annulla")}
                  </button>
                </div>
              </div>
            )}
          </li>
        ))}
      </ul>
      {checks.items.length === 0 && <p className="m-0 text-[13px] text-muted">{t("change.checks.vuoto")}</p>}
      {checks.can_edit && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (newItem.trim()) add.mutate(newItem.trim());
          }}
        >
          <label className="flex min-w-[220px] flex-1 flex-col gap-1">
            <span className="label">{t("change.checks.nuova")}</span>
            <input
              className="field"
              maxLength={300}
              value={newItem}
              onChange={(e) => setNewItem(e.target.value)}
              placeholder={t("change.checks.newExample")}
              data-testid="nuova-verifica"
            />
          </label>
          <button className="btn touch-44" disabled={!newItem.trim() || add.isPending} data-testid="aggiungi-verifica">
            {t("change.checks.addYes")}
          </button>
        </form>
      )}
      <ErrorNote error={m.error ?? add.error ?? remove.error} />
    </section>
  );
}
