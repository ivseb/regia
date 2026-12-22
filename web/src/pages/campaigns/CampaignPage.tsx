import { TabRail } from "../../components/TabRail";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { OptionSelect } from "../../components/select";
import { useStateName } from "../../lib/stateLabels";
import { ErrorNote, Loading, date, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { CeilingBar, StatusChip } from "./campaign-ui";
import { CampaignStages } from "./CampaignStages";
import { CampaignCandidates } from "./CampaignCandidates";
import { CampaignCensus } from "./CampaignCensus";
import { CampaignBaseline } from "./CampaignBaseline";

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

/** Apri e chiudi: le due azioni che cambiano lo stato della campagna. */
function Azioni({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const [closing, setClosing] = useState(false);
  const open = useMutation({
    mutationFn: () => campagnaApi.open(c.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["campagne"] }),
  });
  if (!c.can_manage || c.status === "closed") return null;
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
      {c.status === "open" && (
        <button className="btn" onClick={() => setClosing(true)} aria-haspopup="dialog" data-testid="chiudi-campagna">
          {t("campaign.close")}
        </button>
      )}
      {open.error && <ErrorNote error={open.error} />}
      {closing && <CloseCampaign c={c} onDone={() => setClosing(false)} />}
    </>
  );
}

function CloseCampaign({ c, onDone }: { c: CampagnaPagina; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const stateName = useStateName();
  const type = useQuery({ queryKey: ["type", "business_request"], queryFn: () => api.type("business_request") });
  const [note, setNote] = useState("");
  const [move, setMove] = useState("");
  const close = useSingleSubmission({
    mutationFn: () => campagnaApi.close(c.id, { note, move_over_to: move || undefined }),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["campagne"] });
      onDone();
    },
  });
  return (
    <div
      role="dialog"
      aria-modal="false"
      aria-label={t("campaign.close.titolo")}
      className="fixed inset-x-0 bottom-0 z-30 flex max-h-[85vh] flex-col gap-3 overflow-y-auto border-t-2 border-fg bg-bg p-4 shadow-lg md:inset-x-auto md:right-6 md:bottom-6 md:w-[460px] md:border-2"
      data-testid="chiudi-dialogo"
    >
      <h2 className="m-0 text-[17px] font-bold">{t("campaign.close.titolo")}</h2>
      <p className="m-0 text-[13px] text-muted">{t("campaign.close.testo")}</p>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("campaign.close.nota")}</span>
        <textarea className="field" rows={2} maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label text-muted">{t("campaign.close.sposta")}</span>
        <OptionSelect
          className="field"
          value={move}
          onChange={setMove}
          noneLabel={t("campaign.close.remain")}
          options={(type.data?.states ?? [])
            .filter((s) => s.category !== "done")
            .map((s) => ({ value: s.name, label: stateName(s.name, s.labels) }))}
        />
        <span className="text-[12px] text-muted">{t("campaign.close.moveHelp", { year: c.fiscal_year })}</span>
      </label>
      <ErrorNote error={close.error} />
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary"
          disabled={close.isPending}
          onClick={() => close.mutate()}
          data-testid="conferma-chiusura"
        >
          {t("campaign.close.conferma")}
        </button>
        <button className="btn" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </div>
  );
}
