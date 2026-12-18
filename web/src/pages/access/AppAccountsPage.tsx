// Conti di un'applicazione del catalogo: import da CSV, elenco con i segnali (persona sospesa,
// conto non riconosciuto, privilegi, inattivo), import passati e storico per l'auditor.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useInvioUnico } from "../../ui";
import { Select } from "../../select";
import { useT } from "../../i18n/react";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import { accessApi, type ImportResult } from "../../accessApi";
import { Tag } from "../adminUi";
import { ReviewsNav } from "./ui";

export function AppAccountsPage({ app }: { app: string }) {
  const t = useT();
  const [status, setStatus] = useState<"active" | "removed" | "all">("active");
  const [view, setView] = useState<"conti" | "storico">("conti");
  const v = useQuery({ queryKey: ["access", "accounts", app, status], queryFn: () => accessApi.accounts(app, status) });
  return (
    <>
      <PageHeader path={t("accessi.path")} title={v.data ? v.data.application.title : t("accessi.nav.applications")} />
      <ReviewsNav active="applicazione" />
      <div className="flex max-w-[1100px] flex-col gap-6 px-4 py-4 md:px-7">
        {v.isPending && <Loading />}
        <ErrorNote error={v.error} />
        {v.data && (
          <>
            <p className="m-0 text-muted">
              <Link to="/e/$key" params={{ key: v.data.application.key }} className="font-mono text-[12.5px]">
                {v.data.application.key}
              </Link>
              {" · "}
              {v.data.owner ? t("accessi.apps.owner", { name: v.data.owner.name }) : t("accessi.apps.noOwner")}
            </p>
            {v.data.can_import && <ImportBox app={app} />}
            <nav aria-label={t("accessi.accounts.views")} className="flex gap-5 text-[13px]">
              {(["conti", "storico"] as const).map((k) => (
                <button
                  key={k}
                  type="button"
                  className={`pb-1 ${view === k ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
                  aria-pressed={view === k}
                  onClick={() => setView(k)}
                >
                  {t(`accessi.accounts.view.${k}`)}
                </button>
              ))}
            </nav>
            {view === "conti" ? (
              <section className="flex flex-col gap-2" aria-label={t("accessi.accounts.title")}>
                <SectionTitle
                  aside={
                    <Select
                      className="field w-40 py-1 text-[12.5px]"
                      aria-label={t("accessi.accounts.status")}
                      value={status}
                      onChange={(e) => setStatus(e.target.value as typeof status)}
                    >
                      <option value="active">{t("accessi.accounts.active")}</option>
                      <option value="removed">{t("accessi.accounts.removed")}</option>
                      <option value="all">{t("accessi.accounts.all")}</option>
                    </Select>
                  }
                >
                  {t("accessi.accounts.title")}
                </SectionTitle>
                {v.data.accounts.length === 0 && <p className="m-0 text-muted">{t("accessi.accounts.empty")}</p>}
                <ul className="m-0 flex list-none flex-col p-0">
                  {v.data.accounts.map((a) => (
                    <li
                      key={a.id}
                      className="grid grid-cols-1 gap-x-3 gap-y-1 border-b border-hair py-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_10rem]"
                    >
                      <span className="min-w-0">
                        <span className="font-medium">{a.name || a.account}</span>{" "}
                        <span className="font-mono text-[11.5px] text-muted">{a.account}</span>
                        <span className="block text-[12px] break-all text-muted">{a.email}</span>
                      </span>
                      <span className="flex flex-wrap items-start gap-1 text-[12px]">
                        {a.roles.map((r) => (
                          <Tag key={r} tone="muted">
                            {r}
                          </Tag>
                        ))}
                        {a.privileged && <Tag tone="flag">{t("accessi.hint.privileged")}</Tag>}
                        {a.member_status === "suspended" && (
                          <Tag tone="danger">{t("accessi.hint.memberSuspended")}</Tag>
                        )}
                        {a.member_status === "none" && <Tag tone="flag">{t("accessi.hint.unmatched")}</Tag>}
                        {a.dormant && <Tag tone="muted">{t("accessi.hint.dormant")}</Tag>}
                        {a.revocations_requested > 0 && <Tag tone="flag">{t("accessi.accounts.requested")}</Tag>}
                      </span>
                      <span className="text-[12px] text-muted">
                        {a.status === "removed" && a.removed_at
                          ? t("accessi.accounts.removedOn", { date: fmtDate(a.removed_at) })
                          : a.last_login_at
                            ? t("accessi.hint.lastLogin", { date: fmtDate(a.last_login_at) })
                            : t("accessi.accounts.seenSince", { date: fmtDate(a.first_seen_at) })}
                        {a.member && (
                          <span className="block">{t("accessi.accounts.member", { name: a.member.name })}</span>
                        )}
                      </span>
                    </li>
                  ))}
                </ul>
                {v.data.imports.length > 0 && (
                  <>
                    <SectionTitle>{t("accessi.accounts.imports")}</SectionTitle>
                    <ul className="m-0 flex list-none flex-col p-0 text-[12.5px]">
                      {v.data.imports.map((im) => (
                        <li key={im.id} className="border-b border-hair py-1.5">
                          {fmtDateTime(im.created_at)} · {t(`accessi.accounts.source.${im.source}`)} ·{" "}
                          {t(`accessi.accounts.mode.${im.mode}`)}
                          {im.actor && ` · ${im.actor.name}`}
                          <span className="block text-muted">{countsText(t, im.counts)}</span>
                        </li>
                      ))}
                    </ul>
                  </>
                )}
              </section>
            ) : (
              <History app={app} />
            )}
          </>
        )}
      </div>
    </>
  );
}

function countsText(t: ReturnType<typeof useT>, c: Record<string, number>): string {
  return t("accessi.accounts.counts", {
    added: c.added ?? 0,
    removed: c.removed ?? 0,
    changed: c.changed ?? 0,
    unmatched: c.unmatched ?? 0,
    verified: c.verified ?? 0,
  });
}

function ImportBox({ app }: { app: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [mode, setMode] = useState<"full" | "delta">("full");
  const [res, setRes] = useState<ImportResult | null>(null);
  const run = useInvioUnico({
    mutationFn: () => accessApi.importCSV(app, file as File, mode),
    onSuccess: (r) => {
      setRes(r);
      setFile(null);
      void qc.invalidateQueries({ queryKey: ["access"] });
    },
  });
  return (
    <section className="flex max-w-[720px] flex-col gap-2 border border-hair p-4">
      <SectionTitle>{t("accessi.import.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("accessi.import.help")}</p>
      <pre className="m-0 overflow-x-auto bg-sel/40 p-2 font-mono text-[12px]">{t("accessi.import.example")}</pre>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (file) run.mutate();
        }}
      >
        <label className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="label">{t("accessi.import.file")}</span>
          <input
            type="file"
            accept=".csv,text/csv"
            className="field"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("accessi.import.mode")}</span>
          <Select className="field w-56" value={mode} onChange={(e) => setMode(e.target.value as "full" | "delta")}>
            <option value="full">{t("accessi.accounts.mode.full")}</option>
            <option value="delta">{t("accessi.accounts.mode.delta")}</option>
          </Select>
        </label>
        <button className="btn btn-primary" disabled={!file || run.isPending}>
          {t("accessi.import.run")}
        </button>
      </form>
      <ErrorNote error={run.error} />
      {res && (
        <p className="m-0 text-[12.5px]" role="status">
          {countsText(t, {
            added: res.added,
            removed: res.removed,
            changed: res.changed,
            unmatched: res.unmatched,
            verified: res.verified,
          })}
          {res.errors.length > 0 && (
            <span className="block text-flag">
              {t("accessi.import.skipped", {
                count: res.errors.length,
                rows: res.errors
                  .slice(0, 10)
                  .map((e) => e.row)
                  .join(", "),
              })}
            </span>
          )}
        </p>
      )}
    </section>
  );
}

function History({ app }: { app: string }) {
  const t = useT();
  const h = useQuery({ queryKey: ["access", "history", app], queryFn: () => accessApi.history(app) });
  if (h.isPending) return <Loading />;
  if (h.error) return <ErrorNote error={h.error} />;
  return (
    <section className="flex flex-col gap-2" aria-label={t("accessi.accounts.view.storico")}>
      <p className="m-0 text-[12.5px] text-muted">{t("accessi.history.intro")}</p>
      {h.data.items.length === 0 && <p className="m-0 text-muted">{t("accessi.history.empty")}</p>}
      <ul className="m-0 flex list-none flex-col p-0 text-[12.5px]">
        {h.data.items.map((e) => (
          <li
            key={e.id}
            className="grid grid-cols-1 gap-x-3 border-b border-hair py-1.5 md:grid-cols-[10rem_minmax(0,1fr)]"
          >
            <time dateTime={e.created_at} className="font-mono text-[11.5px] text-muted tabular">
              {fmtDateTime(e.created_at)}
            </time>
            <span>
              <span className="font-mono">{e.account}</span> · {t(`accessi.history.event.${e.event}` as never)}
              {e.roles.length > 0 && <span className="text-muted"> · {e.roles.join(", ")}</span>}
              {e.campaign_number && (
                <>
                  {" · "}
                  <Link to="/configurazione/revisioni-accessi/$number" params={{ number: String(e.campaign_number) }}>
                    {t("accessi.number", { n: e.campaign_number })}
                  </Link>
                </>
              )}
              {e.actor && <span className="text-muted"> · {e.actor.name}</span>}
              {e.note && <span className="block text-muted">«{e.note}»</span>}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
