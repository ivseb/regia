// «Quattro occhi» (docs/quattro-occhi.md, docs/sviluppo/quattro-occhi.md): le modifiche sensibili
// alla configurazione che aspettano una seconda approvazione.
//   /configurazione/modifiche        elenco (da approvare, preparate da me, già decise) e, per
//                                    l'amministratore, l'elenco di cosa passa dai quattro occhi
//   /configurazione/modifiche/$id    una proposta con «Cosa cambia», Approva, Rifiuta e Ritira
// <ProposteInAttesa> è la riga «C'è una modifica in attesa di approvazione» delle pagine di configurazione.
import { useState } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader, useMe } from "../shell";
import { ErrorNote, Loading } from "../ui";
import { useT } from "../i18n/react";
import { fmtDateTime } from "../i18n/format";
import { ChangeList } from "../casa/Bozza";
import { ConfirmButton } from "./adminUi";
import {
  kindName,
  proposalTitle,
  proposalChanges,
  quattroOcchiApi,
  statusKey,
  type Proposal,
} from "../quattroOcchiApi";

const TABS = ["todo", "mine", "decided"] as const;
type Tab = (typeof TABS)[number];

function useIsAdmin() {
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions ?? [];
  return perms.includes("*") || perms.includes("tenant.admin");
}

/** Dopo una decisione si ricaricano le proposte, i numeri di «Da fare» e le pagine di configurazione. */
function useRefresh() {
  const qc = useQueryClient();
  return () => {
    for (const k of [
      ["config-proposals"],
      ["todo"],
      ["notifications"],
      ["approval-policies"],
      ["chi-approva"],
      ["risk-config"],
      ["requirement-config"],
      ["gate"],
      ["processes"],
      ["grc"],
    ])
      void qc.invalidateQueries({ queryKey: k });
  };
}

// ---------------------------------------------------------------------
// Elenco

export function ModifichePage() {
  const t = useT();
  const [tab, setTab] = useState<Tab>("todo");
  const isAdmin = useIsAdmin();
  const list = useQuery({
    queryKey: ["config-proposals", "list", tab],
    queryFn: () =>
      quattroOcchiApi.list(
        tab === "todo" ? { todo: true } : tab === "mine" ? { status: "pending", mine: true } : { status: "all" },
      ),
  });
  const items = (list.data?.items ?? []).filter((p) => tab !== "decided" || p.status !== "pending");
  return (
    <>
      <PageHeader
        path={t("configurazione.quattroOcchi.path")}
        title={t("configurazione.quattroOcchi.title")}
        aiuto={t("configurazione.quattroOcchi.intro")}
      />
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7" data-testid="modifiche-pagina">
        <div role="group" aria-label={t("configurazione.quattroOcchi.title")} className="flex flex-wrap gap-2">
          {TABS.map((k) => (
            <button
              key={k}
              type="button"
              className={`btn touch-44 ${tab === k ? "btn-primary" : ""}`}
              aria-pressed={tab === k}
              onClick={() => setTab(k)}
              data-testid={`modifiche-tab-${k}`}
            >
              {t(`configurazione.quattroOcchi.tab.${k}` as const)}
            </button>
          ))}
        </div>
        <ErrorNote error={list.error} />
        {list.isPending && <Loading className="text-muted" />}
        {list.data && items.length === 0 && (
          <p className="m-0 text-muted">{t(`configurazione.quattroOcchi.empty.${tab}` as const)}</p>
        )}
        {items.length > 0 && (
          <ul className="m-0 flex list-none flex-col p-0" data-testid="modifiche-elenco">
            {items.map((p) => (
              <ProposalRow key={p.id} p={p} />
            ))}
          </ul>
        )}
        <SensitiveSettingsPanel isAdmin={isAdmin} />
      </div>
    </>
  );
}

function ProposalRow({ p }: { p: Proposal }) {
  const t = useT();
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-3" data-testid="modifica-riga">
      <Link
        to="/configurazione/modifiche/$id"
        params={{ id: p.id }}
        className="text-[15px] font-semibold text-accent underline"
      >
        {proposalTitle(p)}
      </Link>
      <span className="text-[12.5px] text-muted">
        {t("configurazione.quattroOcchi.row.by", { name: p.proposed_by ?? "—" })} · {fmtDateTime(p.proposed_at)} ·{" "}
        {t(statusKey(p.status))}
        {p.decided_by
          ? ` · ${t("configurazione.quattroOcchi.row.decidedBy", { status: t(statusKey(p.status)), name: p.decided_by })}`
          : ""}
      </span>
    </li>
  );
}

// ---------------------------------------------------------------------
// Una proposta

export function ModificaPage() {
  const t = useT();
  const { id } = useParams({ strict: false }) as { id: string };
  const refresh = useRefresh();
  const q = useQuery({ queryKey: ["config-proposals", "one", id], queryFn: () => quattroOcchiApi.get(id) });
  const p = q.data;
  const [rejecting, setRejecting] = useState(false);
  const [note, setNote] = useState("");
  const [done, setDone] = useState("");
  const after = () => {
    refresh();
    void q.refetch();
  };
  const approve = useMutation({
    mutationFn: () => quattroOcchiApi.approve(id),
    onSuccess: () => {
      setDone(t("configurazione.quattroOcchi.done.approved"));
      after();
    },
    // Un 409 dice che l'oggetto è cambiato: la proposta è stata segnata come superata.
    onError: after,
  });
  const reject = useMutation({
    mutationFn: () => quattroOcchiApi.reject(id, note.trim()),
    onSuccess: () => {
      setRejecting(false);
      setNote("");
      after();
    },
  });
  const withdraw = useMutation({ mutationFn: () => quattroOcchiApi.withdraw(id), onSuccess: after });
  const changes = p ? proposalChanges(p.sensitive_kind, p.changes ?? []) : [];
  const pending = p?.status === "pending";
  return (
    <>
      <PageHeader
        path={t("configurazione.quattroOcchi.path")}
        title={p ? proposalTitle(p) : t("configurazione.quattroOcchi.title")}
      />
      <div className="flex max-w-3xl flex-col gap-5 px-4 pb-12 md:px-7" data-testid="modifica-pagina">
        <Link to="/configurazione/modifiche" className="text-[12.5px] text-accent underline">
          {t("configurazione.quattroOcchi.back")}
        </Link>
        <ErrorNote error={q.error} />
        {q.isPending && <Loading className="text-muted" />}
        {p && (
          <>
            <section aria-label={t("configurazione.quattroOcchi.detail.object")} className="flex flex-col gap-1">
              <p className="m-0 font-semibold" data-testid="modifica-stato">
                {t(statusKey(p.status))}
              </p>
              <p className="m-0 text-muted">
                {t("configurazione.quattroOcchi.detail.proposed", {
                  name: p.proposed_by ?? "—",
                  when: fmtDateTime(p.proposed_at),
                })}
              </p>
              {p.decided_at && (
                <p className="m-0 text-muted">
                  {t("configurazione.quattroOcchi.detail.decided", {
                    status: t(statusKey(p.status)),
                    name: p.decided_by ?? "—",
                    when: fmtDateTime(p.decided_at),
                  })}
                </p>
              )}
              {p.decision_note && (
                <p className="m-0">{t("configurazione.quattroOcchi.detail.note", { note: p.decision_note })}</p>
              )}
            </section>
            <section
              aria-labelledby="mod-cosa"
              className="flex flex-col gap-2 border border-hair border-l-2 border-l-accent bg-sel/40 p-3"
            >
              <h2 id="mod-cosa" className="m-0 text-[13px] font-semibold">
                {t("configurazione.quattroOcchi.detail.what")}
              </h2>
              {changes.length > 0 ? (
                <ChangeList changes={changes} testId="modifica-differenze" />
              ) : (
                <p className="m-0 text-muted">{t("configurazione.quattroOcchi.detail.noChanges")}</p>
              )}
            </section>
            {pending && p.stale && (
              <p role="alert" className="m-0 border-l-2 border-flag pl-3 text-flag" data-testid="modifica-superata">
                {t("configurazione.quattroOcchi.detail.stale")}
              </p>
            )}
            {pending && !p.can_approve && (
              <p className="m-0 text-muted">
                {t(
                  p.can_withdraw
                    ? "configurazione.quattroOcchi.detail.mineHint"
                    : "configurazione.quattroOcchi.detail.waitHint",
                )}
              </p>
            )}
            {done && (
              <p role="status" className="m-0 font-semibold text-ok">
                {done}
              </p>
            )}
            <ErrorNote error={approve.error ?? reject.error ?? withdraw.error} />
            {pending && (
              <div className="flex flex-wrap items-center gap-2">
                {p.can_approve && !rejecting && (
                  <>
                    <button
                      type="button"
                      className="btn btn-primary touch-44"
                      disabled={approve.isPending || p.stale}
                      onClick={() => approve.mutate()}
                      data-testid="modifica-approva"
                    >
                      {approve.isPending
                        ? t("configurazione.quattroOcchi.approving")
                        : t("configurazione.quattroOcchi.approve")}
                    </button>
                    <button
                      type="button"
                      className="btn touch-44"
                      onClick={() => setRejecting(true)}
                      data-testid="modifica-rifiuta"
                    >
                      {t("configurazione.quattroOcchi.reject")}
                    </button>
                  </>
                )}
                {p.can_withdraw && !rejecting && (
                  <ConfirmButton
                    label={t("configurazione.quattroOcchi.withdraw")}
                    confirm={t("configurazione.quattroOcchi.withdraw.confirm")}
                    pending={withdraw.isPending}
                    onConfirm={() => withdraw.mutate()}
                  />
                )}
              </div>
            )}
            {pending && p.can_approve && rejecting && (
              <form
                className="flex max-w-xl flex-col gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (note.trim()) reject.mutate();
                }}
              >
                <label htmlFor="mod-motivo" className="font-semibold">
                  {t("configurazione.quattroOcchi.reject.label")}
                </label>
                <textarea
                  id="mod-motivo"
                  className="min-h-24 w-full border border-rule bg-bg p-2"
                  value={note}
                  onChange={(e) => setNote(e.target.value)}
                  required
                  maxLength={2000}
                  data-testid="modifica-motivo"
                />
                <span className="text-[12.5px] text-muted">{t("configurazione.quattroOcchi.reject.hint")}</span>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="submit"
                    className="btn btn-danger touch-44"
                    disabled={!note.trim() || reject.isPending}
                    data-testid="modifica-rifiuta-conferma"
                  >
                    {t("configurazione.quattroOcchi.reject.confirm")}
                  </button>
                  <button type="button" className="btn touch-44" onClick={() => setRejecting(false)}>
                    {t("configurazione.quattroOcchi.reject.cancel")}
                  </button>
                </div>
              </form>
            )}
          </>
        )}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// «C'è una modifica in attesa di approvazione»

// ---------------------------------------------------------------------
// L'elenco di cosa è sensibile (solo tenant.admin lo cambia)

function SensitiveSettingsPanel({ isAdmin }: { isAdmin: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["config-sensitive"], queryFn: quattroOcchiApi.sensitive });
  const [draft, setDraft] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const items = q.data?.items ?? [];
  const current = draft ?? items.filter((i) => i.enabled).map((i) => i.kind);
  const save = useMutation({
    mutationFn: (kinds: string[]) => quattroOcchiApi.saveSensitive(kinds),
    onSuccess: (r) => {
      qc.setQueryData(["config-sensitive"], r);
      setDraft(null);
      setSaved(true);
    },
  });
  const toggle = (k: string) => {
    setSaved(false);
    setDraft(current.includes(k) ? current.filter((x) => x !== k) : [...current, k]);
  };
  return (
    <section
      aria-labelledby="mod-sens"
      className="flex max-w-3xl flex-col gap-3 border-t-2 border-rule pt-4"
      data-testid="modifiche-sensibili"
    >
      <h2 id="mod-sens" className="m-0 text-[17px] font-bold">
        {t("configurazione.quattroOcchi.settings.title")}
      </h2>
      <p className="m-0 text-muted">{t("configurazione.quattroOcchi.settings.intro")}</p>
      {!isAdmin && (
        <p className="m-0 text-[12.5px] text-muted">{t("configurazione.quattroOcchi.settings.adminOnly")}</p>
      )}
      <ErrorNote error={q.error ?? save.error} />
      {q.isPending && <Loading className="text-muted" />}
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {items.map((i) => (
          <li key={i.kind}>
            <label className="flex min-h-11 items-start gap-2 md:min-h-0">
              <input
                type="checkbox"
                className="mt-1"
                checked={current.includes(i.kind)}
                disabled={!isAdmin || save.isPending}
                onChange={() => toggle(i.kind)}
                data-testid={`sensibile-${i.kind}`}
              />
              <span>
                {kindName(i.kind)}{" "}
                <span className="text-[12px] text-muted">
                  · {t(`configurazione.quattroOcchi.area.${i.area}` as never)}
                </span>
              </span>
            </label>
          </li>
        ))}
      </ul>
      {isAdmin && (
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={draft === null || save.isPending}
            onClick={() => save.mutate(current)}
            data-testid="sensibili-salva"
          >
            {t("configurazione.quattroOcchi.settings.save")}
          </button>
          {saved && (
            <span role="status" className="text-ok">
              {t("configurazione.quattroOcchi.settings.saved")}
            </span>
          )}
        </div>
      )}
    </section>
  );
}
