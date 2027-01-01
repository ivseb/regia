import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "../../api";
import { Markdown } from "../../components/markdown";
import { reportApi } from "../../api/reportApi";
import { useMe } from "../../shell";
import { ErrorNote, SectionTitle, Loading } from "../../components/ui";
import { Attachments, Comments } from "../collab/Collaboration";
import { usePortalPhase } from "./PortalForm";
import { useT } from "../../i18n/react";
import { portalPriority } from "./portalPriority";
import { ToDecideRequest, useToDecide } from "./PortalDecisions";
import { ProjectStepsBox } from "./PortalProjectSteps";
import { PortalSendbackDecision } from "./PortalSendbackDecision";
import { MoneyAsks } from "../budget/MoneyAsks";
import { PortalProjectView } from "./PortalProjectView";
import { DocsToDo, FromRegia, QuestionHistory } from "./PortalClarifications";
import { OpenQuestions, QuestionsOnly, useQuestionsForMe } from "./PortalQuestions";
import { PortalHeader } from "./PortalHeader";
import { Wizard } from "./PortalWizard";
import { ReturnedBox } from "./PortalReturn";
import { PortalRequestStatus } from "./PortalRequestStatus";
import { PortalRequestActions } from "./PortalRequestActions";
import { PortalRequestAside } from "./PortalRequestAside";

export function PortalRequestPage({ refKey, justSent }: { refKey: string; justSent?: boolean }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const qc = useQueryClient();
  const decisions = useToDecide();
  const questions = useQuestionsForMe();
  const portalOnly = useMe().data?.active_tenant?.member_type === "requester";
  const req = useQuery({ queryKey: ["portal-request", refKey], queryFn: () => reportApi.portalRequest(refKey) });
  const [editing, setEditing] = useState(false);
  const [edited, setEdited] = useState(false);
  const [corrected, setCorrected] = useState(false);
  const [sent, setSent] = useState(false);
  const portal = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: !!req.data?.edit });

  const refreshRequest = () => {
    qc.invalidateQueries({ queryKey: ["portal-request", refKey] });
  };
  const refresh = () => {
    refreshRequest();
    qc.invalidateQueries({ queryKey: ["portal"] });
  };
  // se la richiesta non si apre nel portale ma la persona la vede in Regia, lo si dice, con il collegamento.
  const missing = req.error instanceof ApiError && req.error.status === 404;
  const inRegia = useQuery({
    queryKey: ["portal-request-regia", refKey],
    queryFn: () => api.element(refKey),
    enabled: missing,
    retry: false,
  });
  // A ogni cambiamento in azienda la richiesta si rilegge, e intanto il suo errore sparisce: la pagina resta com'è, con la conferma
  // aperta o il motivo che la persona sta scrivendo.
  const notFound = missing || (!req.data && !req.error && inRegia.isFetched);
  if (missing && !inRegia.isFetched) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  // Un link a /e viene riportato qui dalla shell del portale. Per un progetto
  // si decide sul posto usando esclusivamente i passi restituiti dalla propria posta.
  const element = inRegia.data?.element;
  const hasSteps = !!inRegia.data?.transitions.length;
  const assigned = decisions.data?.find((i) => i.element_key === refKey && i.element_type === "project");
  if (portalOnly && notFound && (element?.type === "project" || assigned)) {
    return (
      <div className="flex max-w-3xl flex-col gap-4 px-4 py-6 md:px-7" data-testid="portale-firme-progetto">
        <header className="flex flex-col gap-1">
          <span className="label text-muted">{t("portal.decisioni.project", { key: refKey })}</span>
          <h1 className="m-0 break-words text-[24px] font-bold">{element?.title ?? assigned?.title}</h1>
          {element?.state && <span className="text-muted">{phaseName(element.state)}</span>}
        </header>
        {inRegia.data && <ProjectStepsBox key={`passi-${refKey}`} detail={inRegia.data} />}
        <ToDecideRequest
          key={refKey}
          refKey={refKey}
          project={inRegia.isSuccess ? (hasSteps ? "quiet" : "alone") : "quiet"}
        />
        <Link to="/portal" className="touch-44 inline-flex items-center self-start text-accent underline">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  // Non dipende dall'errore: mentre la richiesta si rilegge la pagina resta, con la risposta che la persona sta scrivendo.
  if (portalOnly && !req.data && element && element.type !== "project" && !assigned)
    return <QuestionsOnly refKey={refKey} title={element.title} />;
  if (notFound && inRegia.data) {
    return (
      <div className="flex flex-col gap-4 px-4 py-6 md:px-7">
        <FromRegia refKey={refKey} />
        <Link to="/portal" className="text-accent underline max-md:py-2">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  }
  if (req.error)
    return (
      <div className="px-4 py-6 md:px-7">
        <ErrorNote error={req.error} />
        <Link to="/portal" className="text-accent underline max-md:py-2">
          {t("work.portal.backToPortal")}
        </Link>
      </div>
    );
  if (!req.data) return <Loading className="px-4 py-6 text-muted md:px-7" />;
  const r = req.data;
  const project = r.project?.progress;
  const active =
    project && !["cancelled", "done"].includes(project.state_category) && !["cancelled", "done"].includes(r.category)
      ? project
      : null;
  const focus = portalPriority(
    !!decisions.data?.some((i) => i.element_key === r.key),
    !!r.returned ||
      r.clarifications.some((c) => c.kind === "ask" && !c.answered_at) ||
      !!questions.data?.some((i) => i.key === r.key),
    r.asks,
    !!active,
  );
  // Respinta, ritirata, annullata: com'è finita sta in una frase sola nello stato (non in un riquadro a parte).
  const ended = r.category === "cancelled" && !!r.outcome;
  const editEntry = r.edit && portal.data?.entries.find((e) => e.key === r.edit!.entry);
  // Il passaggio in avanti che la invia («Invia»): il modulo di modifica lo offre all'ultimo passo.
  const sendAction = r.actions.find(
    (a) => a.to === r.path.find((p) => p.state === "todo")?.name && !a.comment_required && !a.blocked,
  );
  if (editing && r.edit && portal.data && editEntry) {
    return (
      <Wizard
        entry={editEntry}
        portal={portal.data}
        draft={{
          title: r.edit.title,
          data: { ...r.edit.data, ...(r.edit.sponsor_name ? { sponsor_name: r.edit.sponsor_name } : {}) },
        }}
        edit={{
          key: r.key,
          id: r.id,
          version: r.edit.version,
          returned: r.returned,
          sent: r.edit.sent,
          send: sendAction && !r.edit.sent ? { to: sendAction.to, label: sendAction.label } : undefined,
          onDone: (saved, sent) => {
            setEditing(false);
            if (saved) {
              // Inviata: il messaggio «Quando è pronta, inviala» non ha più senso; corretta dopo l'invio, nemmeno.
              setCorrected(!!r.edit?.sent);
              setEdited(!sent && !r.edit?.sent);
              setSent(!!sent);
              refresh();
            }
            window.scrollTo(0, 0);
          },
        }}
      />
    );
  }
  return (
    <article className="flex flex-col" aria-label={`${r.key} ${r.title}`}>
      <PortalHeader path={`${t("work.portal.path")} / ${r.key}`} title={r.title}>
        {(justSent || sent) && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("work.portal.justSent")}
          </p>
        )}
        {edited && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]">
            {t("portal.return.edited")}
          </p>
        )}
        {corrected && (
          <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="correzione-salvata">
            {t("portal.fix.saved")}
          </p>
        )}
        {r.my_role && (
          <p className="m-0 max-w-2xl text-[13px] text-muted" data-testid="portale-sola-lettura">
            {t("portal.chiarimento.readOnly", { role: r.my_role })}
          </p>
        )}
      </PortalHeader>
      <div className="grid max-w-5xl grid-cols-1 gap-8 px-4 pb-12 md:px-7 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="flex min-w-0 flex-col gap-7">
          <ToDecideRequest refKey={r.key} />
          <OpenQuestions r={r} />
          {focus === "documenti" && <DocsToDo asks={r.asks} />}
          <PortalSendbackDecision refKey={r.key} ended={ended} />
          {!ended && <MoneyAsks refKey={r.key} />}
          {r.returned && !ended && <ReturnedBox note={r.returned} />}
          <section className="flex flex-col gap-3" aria-label={t("work.portal.status")}>
            <SectionTitle>{t("work.portal.status")}</SectionTitle>

            <PortalRequestStatus
              r={r}
              active={active}
              ended={ended}
              showNextAsk={focus === "percorso" && decisions.isSuccess}
            />
            <PortalRequestActions
              r={r}
              sendAction={sendAction}
              canEdit={!!editEntry}
              onEdit={() => setEditing(true)}
              onTransition={() => {
                setEdited(false);
                refresh();
              }}
              onWithdraw={refresh}
            />
          </section>
          <PortalProjectView r={r} />
          {focus !== "documenti" && <DocsToDo asks={r.asks} />}
          <QuestionHistory items={r.clarifications} />
          {r.description && (
            <section className="flex flex-col gap-2" aria-label={t("work.portal.theRequest")}>
              <SectionTitle>{t("work.portal.theNeed")}</SectionTitle>
              <div className="leading-relaxed">
                <Markdown text={r.description} />
              </div>
            </section>
          )}
          <Comments refKey={r.key} />
          <Attachments refKey={r.key} />
        </div>
        <PortalRequestAside r={r} choosesSponsor={editEntry?.sponsor === "requester"} onNudge={refreshRequest} />
      </div>
    </article>
  );
}
