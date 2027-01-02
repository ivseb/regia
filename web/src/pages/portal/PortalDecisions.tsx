// Portale: «Tocca a te decidere». Chi ha solo il ruolo Richiedente ed è sponsor di una
// richiesta riceve l'approvazione da decidere, ma il portale mostrava solo fasi e commenti: qui il riquadro con
// che cosa si approva, l'importo, le righe del budget e i quattro pulsanti. Si appoggia a tre chiamate già
// aperte a chi deve decidere, senza permessi di finanza: la posta delle approvazioni, le righe del budget del
// passo e la decisione (internal/api/elements/elements.go, budget_approvals.go).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type InboxItem } from "../../api";
import { todoApi, type Decision } from "../../api/todoApi";
import { moneyExact } from "../../lib/money";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { BudgetDecision } from "../budget/BudgetDecision";
import { CampaignToDecide } from "../campaigns/CampaignToDecide";
import { projectsApi } from "../../api/projectsApi";
import { Markdown } from "../../components/markdown";
import { ChangeScope } from "../projects/ChangeScope";
import { CRProposal } from "../projects/ProjectBaseline";

const KEY = ["portal", "decisioni"];

/** I passi che aspettano la decisione della persona (non i timesheet); un trasferimento tra due aree non ha una richiesta. */
export function useToDecide() {
  return useQuery({
    queryKey: KEY,
    queryFn: async () => (await api.inbox()).items.filter((i) => i.approval_subject !== "timesheet"),
    staleTime: 15_000,
  });
}

/** «Da decidere» in cima alla casa del portale: una riga per richiesta, con l'importo e «Apri e decidi». */
export function ToDecideHome() {
  const t = useT();
  const q = useToDecide();
  const all = q.data ?? [];
  const items = all.filter((i) => i.element_key);
  const sole = all.filter((i) => !i.element_key);
  if (items.length === 0)
    return sole.length ? (
      <>
        {sole.map((i) => (
          <Riquadro key={i.step_id} item={i} onDone={() => undefined} />
        ))}
      </>
    ) : null;
  return (
    <>
      {sole.map((i) => (
        <Riquadro key={i.step_id} item={i} onDone={() => undefined} />
      ))}
      <section
        className="ux-panel ux-wait flex flex-col gap-2"
        aria-label={t("portal.decisioni.home.title")}
        data-testid="portale-da-decidere"
      >
        <div className="flex items-center justify-between gap-2">
          <h2 className="ux-signal m-0">{t("portal.decisioni.home.title")}</h2>
          <span className="ux-tag">{items.length}</span>
        </div>
        <p className="m-0 text-[14px] text-muted">{t("portal.decisioni.home.intro")}</p>
        <ul className="m-0 flex list-none flex-col gap-0 p-0">
          {items.map((i) => (
            <li key={i.step_id} className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-hair py-2.5">
              <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
                <span className="text-[17px] font-bold">
                  <span className="block text-[12.5px] font-medium text-muted">{i.element_key}</span> {i.title}
                </span>
                <span className="text-[13px] text-muted">{i.stage}</span>
                {i.amount_cents != null && (
                  <span className="text-[13px] tabular">
                    {t("portal.decisioni.home.amount", { amount: moneyExact(i.amount_cents) })}
                  </span>
                )}
              </span>
              {i.approval_subject === "test_acceptance" || i.element_type === "page" ? (
                <Link
                  to="/portal/signature/$step"
                  params={{ step: i.step_id }}
                  className="btn btn-primary touch-44 no-underline"
                  aria-label={t("portal.decisioni.home.openNamed", { title: i.title })}
                >
                  {t("portal.decisioni.home.open")}
                </Link>
              ) : (
                <Link
                  to="/portal/requests/$key"
                  params={{ key: i.element_key }}
                  className="btn btn-primary touch-44 no-underline"
                  aria-label={t("portal.decisioni.home.openNamed", { title: i.title })}
                >
                  {t("portal.decisioni.home.open")}
                </Link>
              )}
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

/**
 * Il riquadro nella pagina della richiesta: compare solo se la persona ha un passo in attesa su quell'elemento. Nella
 * pagina di un progetto «alone» dice anche che non c'è niente da decidere; «quiet» no, perché lì c'è già altro da fare.
 */
export function ToDecideRequest({ refKey, project }: { refKey: string; project?: "alone" | "quiet" }) {
  const t = useT();
  const q = useToDecide();
  const [done, setDone] = useState<{ what: string; decision: Decision } | null>(null);
  const items = (q.data ?? []).filter((i) => i.element_key === refKey);
  if (items.length === 0 && done) {
    return (
      <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="decisione-registrata">
        {t(`portal.decisioni.done.${done.decision}` as Key, { what: done.what })}
      </p>
    );
  }
  if (project && q.error) return <ErrorNote error={q.error} />;
  if (items.length === 0)
    return project === "alone" && q.isSuccess ? (
      <p role="status" className="ux-panel m-0" data-testid="portale-progetto-nessuna-firma">
        {t("portal.decisioni.noProjectStep")}
      </p>
    ) : null;
  return (
    <>
      {items.map((i) =>
        project && i.approval_subject === "test_acceptance" ? (
          <Link
            key={i.step_id}
            to="/portal/signature/$step"
            params={{ step: i.step_id }}
            className="btn btn-primary touch-44 self-start no-underline"
          >
            {t("portal.decisioni.home.openNamed", { title: i.stage })}
          </Link>
        ) : (
          <Riquadro key={i.step_id} item={i} onDone={(decision) => setDone({ what: i.stage, decision })} />
        ),
      )}
    </>
  );
}

function Riquadro({ item, onDone }: { item: InboxItem; onDone: (d: Decision) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const decide = useMutation({
    mutationFn: (d: Decision) => todoApi.decide(item.step_id, d, text.trim()),
    onSuccess: (_r, d) => {
      onDone(d);
      setText("");
      for (const k of [KEY, ["portal"], ["portal-request", item.element_key], ["todo"], ["todo-count"]])
        qc.invalidateQueries({ queryKey: k });
    },
  });
  const needText = !text.trim();
  const go = (d: Decision, label: string, primary = false) => (
    <button
      type="button"
      className={`btn touch-44 ${primary ? "btn-primary" : ""}`}
      disabled={decide.isPending || (d !== "approved" && needText)}
      aria-describedby={d !== "approved" && needText ? `portale-nota-${item.step_id}` : undefined}
      onClick={() => decide.mutate(d)}
    >
      {label}
    </button>
  );
  return (
    <section
      className="ux-panel ux-wait flex flex-col gap-2"
      aria-label={t("portal.decisioni.title")}
      data-testid="portale-decisione"
    >
      <h2 className="m-0 text-[20px] font-bold">{t("portal.decisioni.title")}</h2>
      <dl className="m-0 flex flex-col text-[14px]">
        <div className="grid grid-cols-[120px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
          <dt className="text-muted">{t("portal.decisioni.what")}</dt>
          <dd className="m-0 font-semibold break-words" data-testid="decisione-cosa">
            {item.element_key ? item.stage : `${item.stage}: ${item.title}`}
          </dd>
        </div>
        {item.amount_cents != null && (
          <div className="grid grid-cols-[120px_minmax(0,1fr)] gap-2 border-b border-hair py-1.5">
            <dt className="text-muted">{t("portal.decisioni.amount")}</dt>
            <dd className="m-0 font-semibold tabular" data-testid="decisione-importo">
              {moneyExact(item.amount_cents)}
            </dd>
          </div>
        )}
      </dl>
      {item.approval_subject === "change_request" && <CRInDecisione projectKey={item.element_key} stage={item.stage} />}
      {item.approval_subject === "campaign" && <CampaignToDecide stepId={item.step_id} links={false} />}
      <BudgetDecision stepId={item.approval_subject === "budget" ? item.step_id : undefined} defaultOpen>
        {item.inline_decision ? (
          <>
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{t("portal.decisioni.note")}</span>
              <textarea
                className="field min-h-16"
                value={text}
                onChange={(e) => setText(e.target.value)}
                aria-describedby="portale-decisione-aiuto"
              />
              <span id="portale-decisione-aiuto" className="text-[12.5px] text-muted">
                {t("portal.decisioni.noteHint")}
              </span>
            </label>
            <div className="flex flex-wrap gap-2">
              {go("approved", t("portal.decisioni.approve"), true)}
              {item.element_key && go("approved_with_conditions", t("portal.decisioni.conditions"))}
              {go("deferred", t("portal.decisioni.defer"))}
              {go("rejected", t("portal.decisioni.reject"))}
            </div>
            {needText && (
              <p
                id={`portale-nota-${item.step_id}`}
                className="m-0 text-[12.5px] text-muted"
                data-testid="portale-nota-motivo"
              >
                {t("shell.tweaks.portale.noteNeeded")}
              </p>
            )}
            <ErrorNote error={decide.error} />
          </>
        ) : (
          <p className="m-0 text-[14px]">
            {t("portal.decisioni.inMeeting")}{" "}
            <Link to="/todo" className="text-accent underline">
              {t("portal.decisioni.todo")}
            </Link>
          </p>
        )}
      </BudgetDecision>
    </section>
  );
}

/**
 * La change request da decidere: titolo, motivo con le strade proposte,
 * scadenza e budget chiesti e che cosa succede se si approva o si respinge. Prima si leggeva solo «Change
 * request: CR-1» e il resto stava nell'applicazione interna.
 */
function CRInDecisione({ projectKey, stage }: { projectKey: string; stage: string }) {
  const t = useT();
  const crKey = /\b[A-Z][A-Z0-9]*-\d+\b/.exec(stage)?.[0];
  const list = useQuery({
    queryKey: ["project-change-requests", projectKey],
    queryFn: () => projectsApi.changeRequests(projectKey),
    retry: false,
  });
  const cr = list.data?.items.find((c) => c.key === crKey) ?? list.data?.items.find((c) => c.status === "pending");
  if (!cr) return null;
  return (
    <div className="flex flex-col gap-2 text-[14px]" data-testid="decisione-cr">
      <p className="m-0 font-semibold">
        {cr.key} · {cr.title}
      </p>
      {cr.reason && (
        <div className="max-w-2xl">
          <Markdown text={cr.reason} />
        </div>
      )}
      <ChangeScope cr={cr} />
      <CRProposal cr={cr} />
      {(!!cr.proposed_end || cr.proposed_budget_cents != null) && (
        <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px] text-muted">
          <li>{t("portal.decisioni.cr.ifApprove")}</li>
          <li>{t("portal.decisioni.cr.ifReject")}</li>
        </ul>
      )}
    </div>
  );
}
