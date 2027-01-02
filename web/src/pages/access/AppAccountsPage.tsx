// Conti di un'applicazione del catalogo: import da CSV, elenco con i segnali (persona sospesa,
// conto non riconosciuto, privilegi, inattivo), import passati e storico per l'auditor.
import { useState } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { accessApi, type AccountFilter, type ImportResult } from "../../api/accessApi";
import { validateAccountsSearch, type AccountsSearch } from "../../routeSearch";
import { ACCOUNTS_PAGE, AccountsList } from "./AccountsList";
import { countsText } from "./accountCounts";
import { ReviewsNav } from "./ui";

export function AppAccountsPage({ app }: { app: string }) {
  const t = useT();
  const search = validateAccountsSearch(useSearch({ strict: false }));
  const navigate = useNavigate();
  const setSearch = (next: AccountsSearch) =>
    void navigate({
      to: "/settings/access-reviews/applications/$app",
      params: { app },
      search: next,
      replace: true,
      resetScroll: false,
    });
  const filter: AccountFilter = {
    status: search.status ?? "active",
    q: search.q,
    signal: search.signal,
    sort: search.sort,
    limit: ACCOUNTS_PAGE,
    offset: ((search.page ?? 1) - 1) * ACCOUNTS_PAGE,
  };
  const [view, setView] = useState<"accounts" | "history">("accounts");
  const v = useQuery({
    queryKey: ["access", "accounts", app, filter],
    queryFn: () => accessApi.accounts(app, filter),
    placeholderData: keepPreviousData,
  });
  return (
    <>
      <PageHeader path={t("access.path")} title={v.data ? v.data.application.title : t("access.nav.applications")} />
      <ReviewsNav active="application" />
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
              {v.data.owner ? t("access.apps.owner", { name: v.data.owner.name }) : t("access.apps.noOwner")}
            </p>
            {v.data.can_import && <ImportBox app={app} />}
            <nav aria-label={t("access.accounts.views")} className="flex gap-5 text-[13px]">
              {(["accounts", "history"] as const).map((k) => (
                <button
                  key={k}
                  type="button"
                  className={`pb-1 ${view === k ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
                  aria-pressed={view === k}
                  onClick={() => setView(k)}
                >
                  {t(`access.accounts.view.${k}`)}
                </button>
              ))}
            </nav>
            {view === "accounts" ? (
              <AccountsList data={v.data} search={search} onSearch={setSearch} busy={v.isFetching} />
            ) : (
              <History app={app} />
            )}
          </>
        )}
      </div>
    </>
  );
}

function ImportBox({ app }: { app: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [mode, setMode] = useState<"full" | "delta">("full");
  const [res, setRes] = useState<ImportResult | null>(null);
  const run = useSingleSubmission({
    mutationFn: () => accessApi.importCSV(app, file as File, mode),
    onSuccess: (r) => {
      setRes(r);
      setFile(null);
      void qc.invalidateQueries({ queryKey: ["access"] });
    },
  });
  return (
    <section className="flex max-w-[720px] flex-col gap-2 border border-hair p-4">
      <SectionTitle>{t("access.import.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("access.import.help")}</p>
      <pre className="m-0 overflow-x-auto bg-sel/40 p-2 font-mono text-[12px]">{t("access.import.example")}</pre>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (file) run.mutate();
        }}
      >
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{t("access.import.file")}</span>
          <input
            type="file"
            accept=".csv,text/csv"
            className="field"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.import.mode")}</span>
          <Select className="field w-56" value={mode} onChange={(e) => setMode(e.target.value as "full" | "delta")}>
            <option value="full">{t("access.accounts.mode.full")}</option>
            <option value="delta">{t("access.accounts.mode.delta")}</option>
          </Select>
        </label>
        <button className="btn btn-primary" disabled={!file || run.isPending}>
          {t("access.import.run")}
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
              {t("access.import.skipped", {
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
    <section className="flex flex-col gap-2" aria-label={t("access.accounts.view.history")}>
      <p className="m-0 text-[12.5px] text-muted">{t("access.history.intro")}</p>
      {h.data.items.length === 0 && <p className="m-0 text-muted">{t("access.history.empty")}</p>}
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
              <span className="font-mono">{e.account}</span> · {t(`access.history.event.${e.event}` as never)}
              {e.roles.length > 0 && <span className="text-muted"> · {e.roles.join(", ")}</span>}
              {e.campaign_number && (
                <>
                  {" · "}
                  <Link to="/settings/access-reviews/$number" params={{ number: String(e.campaign_number) }}>
                    {t("access.number", { n: e.campaign_number })}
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
