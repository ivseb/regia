import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { securityWork, type WorkList, type WorkRecord } from "../../securityWorkApi";
import { Select } from "../../select";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { ConfirmButton } from "../adminUi";

function useRefresh() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["security-work"] });
}

export function SecureAssignments({ test, concluded }: { test: string; concluded: boolean }) {
  const t = useT();
  const work = useQuery({
    queryKey: ["security-work", "test", test],
    queryFn: () => securityWork.list(test),
    gcTime: 0,
    refetchInterval: 60_000,
  });
  const closed = concluded || !work.data?.people.length || !work.data?.changes.length;
  if (work.error) return <ErrorNote error={work.error} />;
  if (!work.data) return <Loading />;
  if (concluded && !work.data.items.length) return null;
  return (
    <section className="flex min-w-0 flex-col gap-3" data-testid="security-work" aria-label={t("fornitori.work.title")}>
      <SectionTitle>{t("fornitori.work.title")}</SectionTitle>
      {work.data.items.map((row) => (
        <InternalRecord key={row.id} row={row} atTest />
      ))}
      {!concluded &&
        (closed ? (
          <p className="m-0 max-w-3xl text-sm text-muted">
            {!work.data.people.length && t("fornitori.work.noPeople")}{" "}
            {!work.data.changes.length && t("fornitori.work.noChanges")}
          </p>
        ) : (
          <NewAssignment key={test} test={test} data={work.data} />
        ))}
    </section>
  );
}

function NewAssignment({ test, data }: { test: string; data: WorkList }) {
  const t = useT();
  const refresh = useRefresh();
  const [person, setPerson] = useState("");
  const [change, setChange] = useState("");
  const [scope, setScope] = useState("");
  const [materials, setMaterials] = useState("");
  const [end, setEnd] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [open, setOpen] = useState(false);
  const assign = useMutation({
    mutationFn: () =>
      securityWork.assign(test, {
        member_id: person,
        change_id: change,
        scope,
        materials,
        expires_at: new Date(end).toISOString(),
      }),
    onSuccess: async () => {
      setPerson("");
      setChange("");
      setScope("");
      setMaterials("");
      setEnd("");
      setConfirmed(false);
      setOpen(false);
      await refresh();
    },
  });
  const delta = Date.parse(end) - Date.now();
  const invalidDate = !(delta > 0 && delta <= 366 * 86_400_000);
  const invalid = assign.isPending || !person || !change || invalidDate || !scope.trim() || !confirmed;
  return (
    <details open={open} onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer font-semibold text-accent">{t("fornitori.work.new")}</summary>
      <form
        className="mt-3 flex max-w-3xl flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!invalid) assign.mutate();
        }}
      >
        <p className="m-0 text-sm text-muted">{t("fornitori.work.hint")}</p>
        <div className="grid min-w-0 gap-3 md:grid-cols-2">
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("fornitori.work.person")}</span>
            <Select
              className="field min-w-0"
              value={person}
              onChange={(e) => {
                setPerson(e.target.value);
                setConfirmed(false);
              }}
            >
              <option value="">{t("fornitori.work.choose")}</option>
              {data.people.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("fornitori.work.change")}</span>
            <Select
              className="field min-w-0"
              value={change}
              onChange={(e) => {
                setChange(e.target.value);
                setConfirmed(false);
              }}
            >
              <option value="">{t("fornitori.work.choose")}</option>
              {data.changes.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{t("fornitori.work.expires")}</span>
          <input
            type="datetime-local"
            className="field max-w-full self-start"
            required
            value={end}
            onChange={(e) => {
              setEnd(e.target.value);
              setConfirmed(false);
            }}
          />
          {end && invalidDate && <span className="text-sm text-danger">{t("fornitori.work.invalidDate")}</span>}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("fornitori.work.scope")}</span>
          <textarea
            className="field"
            rows={3}
            maxLength={2000}
            required
            value={scope}
            onChange={(e) => {
              setScope(e.target.value);
              setConfirmed(false);
            }}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("fornitori.work.materials")}</span>
          <textarea
            className="field"
            rows={3}
            maxLength={10000}
            value={materials}
            onChange={(e) => {
              setMaterials(e.target.value);
              setConfirmed(false);
            }}
          />
        </label>
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" checked={confirmed} required onChange={(e) => setConfirmed(e.target.checked)} />
          {t("fornitori.work.confirm")}
        </label>
        <ErrorNote error={assign.error} />
        <button className="btn btn-primary self-start" disabled={invalid}>
          {t("fornitori.work.assign")}
        </button>
      </form>
    </details>
  );
}

function InternalRecord({ row, atTest }: { row: WorkRecord; atTest?: boolean }) {
  const t = useT();
  const refresh = useRefresh();
  const review = useMutation({
    mutationFn: (decision: "approve" | "revoke") => securityWork.review(row.test, row.id, decision),
    onSuccess: refresh,
  });
  const status = row.revoked_at
    ? "revoked"
    : row.approved_at
      ? "approved"
      : row.submitted_at
        ? "submitted"
        : !row.active
          ? "closed"
          : row.taken_at
            ? "taken"
            : "pending";
  return (
    <article
      className="min-w-0 border-l-2 border-hair pl-3 text-sm [overflow-wrap:anywhere]"
      data-testid="security-work-record"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <strong>{row.person}</strong>
        {atTest ? (
          <Link to="/e/$key" params={{ key: row.change }}>
            {row.change}
          </Link>
        ) : (
          <Link to="/sicurezza/test/$key" params={{ key: row.test }}>
            {row.test}
          </Link>
        )}
        <span className="font-semibold">{t(`fornitori.work.${status}`)}</span>
      </div>
      <p className="my-1 text-muted">{t("fornitori.work.until", { date: fmtDateTime(row.expires_at) })}</p>
      <p className="my-1 whitespace-pre-wrap">{row.scope}</p>
      {row.materials && (
        <details>
          <summary className="cursor-pointer">{t("fornitori.work.shared")}</summary>
          <p className="whitespace-pre-wrap">{row.materials}</p>
        </details>
      )}
      {row.submitted_at && (
        <details open={!row.approved_at && !row.revoked_at}>
          <summary className="cursor-pointer font-medium">
            {t("fornitori.work.received", { date: fmtDateTime(row.submitted_at) })}
          </summary>
          <p className="whitespace-pre-wrap">{row.report}</p>
        </details>
      )}
      {row.approved_at && (
        <span className="text-muted">
          {t("fornitori.work.signed", { name: row.approver, date: fmtDateTime(row.approved_at) })}
        </span>
      )}
      {atTest && !row.approved_at && !row.revoked_at && (row.submitted_at || row.active) && (
        <div className="mt-2 flex flex-wrap gap-2">
          {row.submitted_at && (
            <ConfirmButton
              label={t("fornitori.work.approve")}
              confirm={t("fornitori.work.confirmApprove")}
              onConfirm={() => review.mutate("approve")}
              disabled={review.isPending}
              pending={review.isPending}
            />
          )}
          <ConfirmButton
            label={t("fornitori.work.revoke")}
            confirm={t("fornitori.work.confirmRevoke")}
            onConfirm={() => review.mutate("revoke")}
            danger
            disabled={review.isPending}
            pending={review.isPending}
          />
        </div>
      )}
      <ErrorNote error={review.error} />
    </article>
  );
}

export function SupplierReports({ change }: { change: string }) {
  const t = useT();
  const work = useQuery({
    queryKey: ["security-work", "change", change],
    queryFn: () => securityWork.approved(change),
    gcTime: 0,
  });
  if (work.error) return <ErrorNote error={work.error} />;
  if (!work.data?.items.length) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      data-testid="supplier-reports"
      aria-label={t("fornitori.work.reports")}
    >
      <SectionTitle>{t("fornitori.work.reports")}</SectionTitle>
      {work.data.items.map((row) => (
        <InternalRecord key={row.id} row={row} />
      ))}
    </section>
  );
}
