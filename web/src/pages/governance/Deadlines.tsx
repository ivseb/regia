// Scadenze (docs/waivers.md): la coda unica di deroghe, eccezioni, piani di rimedio, tappe e deroghe dei gate,
// con i filtri per tipo, stato, organo e finestra di giorni; raggruppata per mese. Rinnova, revoca e segna
// la tappa da qui; su telefono le righe sono schede.
import { useMemo, useState } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { PageHeader } from "../../shell";
import { GrcTabs } from "../../components/portfolio-ui";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { validateDeadlinesSearch, type DeadlinesSearch } from "../../routeSearch";
import { waiversApi, type DeadlineItem, type DeadlineKind } from "../../api/waiversApi";

const KINDS: DeadlineKind[] = [
  "acceptance_condition",
  "waiver",
  "exception",
  "remediation_plan",
  "step",
  "override_gate",
  "pentest",
  "evidence",
  "review",
  "treatment",
];
const STATUSES = ["active", "expired", "todo", "late"] as const;
const WINDOWS = [30, 60, 90, 180];

/** AAAA-MM del giorno di scadenza: la chiave del gruppo. */
const monthOf = (iso: string) => iso.slice(0, 7);

export function ScadenzePage() {
  const t = useT();
  // I filtri stanno nell'indirizzo: aperta una scadenza, «indietro» ritrova l'elenco com'era.
  const search = validateDeadlinesSearch(useSearch({ strict: false }));
  const { kind = "", status = "", body = "", within = 0 } = search;
  const navigate = useNavigate();
  const set = (part: DeadlinesSearch) =>
    void navigate({ to: "/deadlines", search: { ...search, ...part }, replace: true, resetScroll: false });
  const q = useQuery({
    queryKey: ["deadlines", search],
    queryFn: () => waiversApi.deadlines(search),
    placeholderData: keepPreviousData,
  });
  const bodies = q.data?.bodies ?? [];
  const items = q.data?.items ?? [];
  const nothing = !!q.data && items.length === 0 && !kind && !status && !body && !within;
  const groups = useMemo(() => {
    const m = new Map<string, DeadlineItem[]>();
    for (const it of items) m.set(monthOf(it.due_on), [...(m.get(monthOf(it.due_on)) ?? []), it]);
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [items]);
  const monthName = (ym: string) =>
    new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" }).format(
      new Date(`${ym}-01T00:00:00Z`),
    );

  return (
    <>
      <PageHeader
        path={t("waivers.scadenze.path")}
        title={t("waivers.scadenze.title")}
        aiuto={t("waivers.scadenze.intro")}
      />
      <GrcTabs />
      <div className="flex min-w-0 flex-col gap-5 px-4 pt-5 pb-10 md:px-7" data-testid="scadenze">
        {!nothing && (
          <div className="flex flex-wrap items-end gap-3" role="search" aria-label={t("waivers.scadenze.filters")}>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("waivers.scadenze.f.kind")}</span>
              <Select
                className="field"
                value={kind}
                onChange={(e) => set({ kind: e.target.value || undefined })}
                data-testid="scadenze-tipo"
              >
                <option value="">{t("waivers.scadenze.f.all")}</option>
                {KINDS.map((k) => (
                  <option key={k} value={k}>
                    {t(`waivers.kind.${k}`)}
                    {q.data?.counts[k] != null ? ` (${q.data.counts[k]})` : ""}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("waivers.scadenze.f.status")}</span>
              <Select
                className="field"
                value={status}
                onChange={(e) => set({ status: e.target.value || undefined })}
                data-testid="scadenze-stato"
              >
                <option value="">{t("waivers.scadenze.f.all")}</option>
                {STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {t(`waivers.status.${s}`)}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label">{t("waivers.scadenze.f.within")}</span>
              <Select
                className="field"
                value={String(within)}
                onChange={(e) => set({ within: Number(e.target.value) || undefined })}
                data-testid="scadenze-entro"
              >
                <option value="0">{t("waivers.scadenze.f.anyTime")}</option>
                {WINDOWS.map((d) => (
                  <option key={d} value={d}>
                    {t("waivers.scadenze.f.days", { count: d })}
                  </option>
                ))}
              </Select>
            </label>
            {(bodies.length > 0 || body) && (
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label">{t("waivers.scadenze.f.body")}</span>
                <Select
                  className="field"
                  value={body}
                  onChange={(e) => set({ body: e.target.value || undefined })}
                  data-testid="scadenze-organo"
                >
                  <option value="">{t("waivers.scadenze.f.all")}</option>
                  {bodies.map((b) => (
                    <option key={b.value} value={b.value}>
                      {b.name}
                    </option>
                  ))}
                  {/* Un organo scelto che non ha più scadenze resta in elenco, così si vede che cosa filtra. */}
                  {q.data && body && !bodies.some((b) => b.value === body) && (
                    <option value={body}>{t("waivers.scadenze.f.bodyGone")}</option>
                  )}
                </Select>
              </label>
            )}
          </div>
        )}
        <ErrorNote error={q.error} />
        {q.isPending && <Loading className="m-0 text-muted" />}
        {q.data && items.length === 0 && (
          <EmptyState
            title={t("waivers.scadenze.emptyTitle")}
            text={t(nothing ? "waivers.scadenze.nothingYet" : "waivers.scadenze.emptyText")}
          />
        )}
        {groups.map(([ym, list]) => (
          <section key={ym} className="flex min-w-0 flex-col gap-2" aria-label={monthName(ym)}>
            <h2 className="m-0 border-b border-hair pb-1 text-[15px] font-semibold capitalize">{monthName(ym)}</h2>
            <ul className="m-0 flex list-none flex-col gap-2 p-0">
              {list.map((it) => (
                <Row key={`${it.kind}:${it.id}`} it={it} />
              ))}
            </ul>
          </section>
        ))}
      </div>
    </>
  );
}

function Row({ it }: { it: DeadlineItem }) {
  const t = useT();
  const [open, setOpen] = useState<"renew" | "revoke" | "step" | null>(null);
  const late = it.status === "expired" || it.status === "late";
  const can = (a: string) => it.actions.includes(a as never);
  return (
    <li className="flex min-w-0 flex-col gap-2 border border-hair p-3" data-testid={`scadenza-${it.kind}`}>
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-[12px] font-semibold text-muted">{t(`waivers.kind.${it.kind}`)}</span>
        {/* Eccezioni e piani di rimedio non sono elementi: si aprono nel registro delle eccezioni. */}
        {it.kind === "acceptance_condition" ? (
          <Link className="text-accent underline" to="/portal/programs">
            {it.key}
          </Link>
        ) : it.kind === "exception" || it.kind === "remediation_plan" || it.kind === "step" ? (
          <Link
            to="/devsecops/vulnerabilities"
            search={{ view: "exceptions" }}
            className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
          >
            {it.key}
          </Link>
        ) : it.ref ? (
          <Link
            to="/e/$key"
            params={{ key: it.ref }}
            className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
          >
            {it.key}
          </Link>
        ) : (
          <span className="font-mono text-[12.5px]">{it.key}</span>
        )}
        <span className="min-w-0 break-words font-semibold">{it.object}</span>
        <span className={`ml-auto tabular text-[13px] ${late ? "font-semibold text-flag" : ""}`}>
          {fmtDate(it.due_on)} ·{" "}
          {late
            ? t("waivers.scadenze.late", { count: Math.abs(it.days_left) })
            : t("waivers.scadenze.left", { count: it.days_left })}
        </span>
      </div>
      <div className="flex min-w-0 flex-wrap gap-x-4 gap-y-0.5 text-[12.5px] text-muted">
        <span>{t(`waivers.status.${it.status}`)}</span>
        {it.class && <span>{t("waivers.scadenze.class", { name: it.class })}</span>}
        {it.max_renewals != null && (
          <span>{t("waivers.scadenze.renewals", { used: it.renewals, max: it.max_renewals })}</span>
        )}
        {it.body && <span>{t("waivers.scadenze.bodyIs", { name: it.body })}</span>}
        {it.owner && <span>{t("waivers.scadenze.owner", { name: it.owner })}</span>}
        {it.parent && <span>{t("waivers.scadenze.plan", { key: it.parent })}</span>}
      </div>
      {(can("renew") || can("revoke") || can("step_done")) && (
        <div className="flex flex-wrap gap-2">
          {can("renew") && (
            <button
              type="button"
              className="btn touch-44"
              onClick={() => setOpen(open === "renew" ? null : "renew")}
              aria-expanded={open === "renew"}
            >
              {t("waivers.scadenze.renew")}
            </button>
          )}
          {can("step_done") && (
            <button
              type="button"
              className="btn touch-44"
              onClick={() => setOpen(open === "step" ? null : "step")}
              aria-expanded={open === "step"}
            >
              {t("waivers.scadenze.stepDone")}
            </button>
          )}
          {can("revoke") && it.kind !== "waiver" && (
            <button
              type="button"
              className="btn touch-44"
              onClick={() => setOpen(open === "revoke" ? null : "revoke")}
              aria-expanded={open === "revoke"}
            >
              {t("waivers.scadenze.revoke")}
            </button>
          )}
        </div>
      )}
      {open && <Panel it={it} mode={open} onDone={() => setOpen(null)} />}
    </li>
  );
}

function Panel({ it, mode, onDone }: { it: DeadlineItem; mode: "renew" | "revoke" | "step"; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const [until, setUntil] = useState("");
  const run = useMutation({
    mutationFn: () => {
      if (mode === "step") return waiversApi.stepDone(it.id, text);
      if (mode === "revoke")
        return it.kind === "override_gate"
          ? waiversApi.revokeOverride(it.id, text)
          : waiversApi.revokeVuln(it.id, text);
      if (it.kind === "waiver") return waiversApi.renewRequirement(it.key, { reason: text, expires_on: until });
      return waiversApi.renewVuln(it.id, { reason: text, until });
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["deadlines"] });
      void qc.invalidateQueries({ queryKey: ["todo"] });
      onDone();
    },
  });
  const needsDate = mode === "renew";
  const ok = (mode === "step" || text.trim().length > 0) && (!needsDate || until !== "");
  return (
    <form
      className="flex min-w-0 flex-col gap-3 border-l-2 border-accent pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (ok) run.mutate();
      }}
      data-testid="scadenza-pannello"
    >
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t(`waivers.scadenze.p.${mode}`)}</span>
        <textarea
          className="field min-h-20"
          value={text}
          onChange={(e) => setText(e.target.value)}
          required={mode !== "step"}
        />
      </label>
      {needsDate && (
        <label className="flex min-w-0 flex-col gap-1 sm:max-w-xs">
          <span className="label">{t("waivers.scadenze.p.until")}</span>
          <input className="field" type="date" value={until} onChange={(e) => setUntil(e.target.value)} required />
        </label>
      )}
      <ErrorNote error={run.error} />
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary touch-44" disabled={!ok || run.isPending}>
          {t(`waivers.scadenze.p.go.${mode}`)}
        </button>
        <button type="button" className="btn touch-44" onClick={onDone}>
          {t("waivers.scadenze.p.cancel")}
        </button>
      </div>
    </form>
  );
}
