import { TabRail } from "../../components/TabRail";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { ErrorNote, Loading, date } from "../../components/ui";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { CeilingBar, StatusChip } from "./campaign-ui";
import { CampaignStages } from "./CampaignStages";
import { CampaignCandidates } from "./CampaignCandidates";
import { CampaignCensus } from "./CampaignCensus";
import { CampaignBaseline } from "./CampaignBaseline";
import { AskApproval } from "./AskApproval";
import { CampaignApproval } from "./CampaignApproval";
import { CloseCampaign } from "./CloseCampaign";
import { ReopenCampaign } from "./ReopenCampaign";

// La pagina di una campagna, a schede: fasi e scadenze, candidature, censimento e baseline.

const SCHEDE = ["fasi", "candidature", "censimento", "baseline"] as const;
type Tab = (typeof SCHEDE)[number];
const NOMI: Record<Tab, Key> = {
  fasi: "campaign.scheda.fasi",
  candidature: "campaign.scheda.candidature",
  censimento: "campaign.scheda.censimento",
  baseline: "campaign.scheda.baseline",
};

export function CampagnaPage({ id }: { id: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", id], queryFn: () => campagnaApi.get(id) });
  const [scheda, setTab] = useState<Tab>("censimento");
  const c = q.data;
  return (
    <>
      <PageHeader path={t("campaign.crumb")} title={c?.title ?? t("campaign.title")} actions={c && <Azioni c={c} />} />
      <div className="flex flex-col gap-4 px-4 pb-10 md:px-7">
        <Link to="/campaigns" className="w-fit text-[13px]">
          ← {t("campaign.tutte")}
        </Link>
        {q.isLoading && <Loading />}
        {q.error && <ErrorNote error={q.error} />}
        {c && (
          <>
            <div className="flex flex-col gap-2 md:grid md:grid-cols-[auto_minmax(0,1fr)] md:items-center md:gap-6">
              <div className="flex flex-wrap items-center gap-2 text-[13px] text-muted">
                <StatusChip status={c.status} />
                <span>{t("campaign.esercizio", { year: c.fiscal_year })}</span>
                {c.status === "closed" && c.closed_at && (
                  <span>· {t("campaign.closedOn", { when: date(c.closed_at) })}</span>
                )}
              </div>
              <CeilingBar envelope={c.envelope_cents} used={c.committed_cents} />
            </div>
            <CampaignApproval c={c} />
            <TabRail>
              <div
                role="tablist"
                aria-label={t("campaign.schede")}
                className="flex gap-6 overflow-x-auto border-b border-hair"
              >
                {SCHEDE.map((k) => (
                  <button
                    key={k}
                    role="tab"
                    id={`scheda-${k}`}
                    aria-selected={scheda === k}
                    aria-controls="pannello-campagna"
                    data-testid={`scheda-${k}`}
                    onClick={() => setTab(k)}
                    className={`touch-44 shrink-0 bg-transparent pb-2.5 ${scheda === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
                  >
                    {t(NOMI[k])}
                  </button>
                ))}
              </div>
            </TabRail>
            <div
              role="tabpanel"
              id="pannello-campagna"
              aria-labelledby={`scheda-${scheda}`}
              className="flex flex-col gap-4"
            >
              {scheda === "fasi" && <CampaignStages c={c} />}
              {scheda === "candidature" && <CampaignCandidates c={c} />}
              {scheda === "censimento" && <CampaignCensus c={c} />}
              {scheda === "baseline" && <CampaignBaseline c={c} />}
            </div>
          </>
        )}
      </div>
    </>
  );
}

/** Apri, chiudi e riapri: le azioni che cambiano lo stato della campagna. Se adesso non si può, al posto del pulsante c'è il perché. */
function Azioni({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const [dialog, setDialog] = useState<"close" | "reopen" | "approve" | null>(null);
  const open = useMutation({
    mutationFn: () => campagnaApi.open(c.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["campagne"] }),
  });
  if (!c.can_manage) return null;
  const tooEarly = c.status === "open" && c.closes_from && !c.can_close_early;
  const sent = c.status === "closed" ? c.budgets_sent : 0;
  // Con una decisione in corso o già presa non si riapre e non si chiede di nuovo: lo dice il riquadro sotto il titolo.
  const settled = !!c.approval?.approved_at || c.approval?.request?.status === "pending";
  return (
    <>
      {c.status === "draft" && (
        <button
          className="btn btn-primary"
          disabled={open.isPending}
          onClick={() => open.mutate()}
          data-testid="apri-campagna"
        >
          {t("campaign.open")}
        </button>
      )}
      {(tooEarly || (sent > 0 && !settled)) && (
        <span className="text-[13px] text-muted" data-testid="perche-no">
          {tooEarly
            ? t("campaign.close.from", { date: date(c.closes_from) })
            : t("campaign.reopen.sent", { count: sent })}
        </span>
      )}
      {c.status === "open" && !tooEarly && (
        <button className="btn" onClick={() => setDialog("close")} aria-haspopup="dialog" data-testid="chiudi-campagna">
          {t("campaign.close")}
        </button>
      )}
      {c.status === "closed" && !settled && (
        <button className="btn btn-primary" onClick={() => setDialog("approve")} aria-haspopup="dialog">
          {t("campaign.approval.ask")}
        </button>
      )}
      {c.status === "closed" && sent === 0 && !settled && (
        <button className="btn" onClick={() => setDialog("reopen")} aria-haspopup="dialog">
          {t("campaign.reopen")}
        </button>
      )}
      {open.error && <ErrorNote error={open.error} />}
      {dialog === "close" && <CloseCampaign c={c} onDone={() => setDialog(null)} />}
      {dialog === "approve" && <AskApproval c={c} onDone={() => setDialog(null)} />}
      {dialog === "reopen" && <ReopenCampaign c={c} onDone={() => setDialog(null)} />}
    </>
  );
}
