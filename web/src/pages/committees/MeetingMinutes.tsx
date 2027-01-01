import { useMeetingApi } from "../../api/cabSessionApi";
import { useMemo, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import type { MeetingDetail } from "../../api";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { loc } from "../../i18n/format";
import { ApproveMinutes } from "./ApproveMinutes";
import { decidedAfter, itemNames, minutesBasis } from "./minutesModel";
import { PageMarkdown } from "../../components/kbMarkdown";

export function Minutes({ m, onDone }: { m: MeetingDetail; onDone: (m: MeetingDetail) => void }) {
  const portfolioApi = useMeetingApi();
  const t = useT();
  // Ciò che è stato toccato e non ancora salvato; senza, si vede il verbale salvato o, se non c'è, la bozza generata.
  const [edited, setEdited] = useState<{ text: string; basis: string | null } | null>(null);
  const dirty = edited !== null;
  const text = edited?.text ?? m.minutes ?? m.minutes_draft;
  // Il momento della bozza generata da cui parte il testo sullo schermo; null se si ritocca quello salvato.
  const basis = edited ? edited.basis : m.minutes == null ? m.minutes_draft_at : null;
  const missing = decidedAfter(m.items, minutesBasis(basis, m.minutes_based_at));
  const regenerate = () => setEdited({ text: m.minutes_draft, basis: m.minutes_draft_at });
  const save = useMutation({
    mutationFn: () => portfolioApi.saveMinutes(m.id, text, basis),
    onSuccess: (d) => {
      setEdited(null);
      onDone(d);
    },
  });
  const approve = useMutation({
    mutationFn: async () => {
      if (dirty) await portfolioApi.saveMinutes(m.id, text, basis);
      return portfolioApi.approveMinutes(m.id);
    },
    onSuccess: (d) => {
      setEdited(null);
      onDone(d);
    },
  });
  const changedFromDraft = useMemo(
    () => m.minutes != null && m.minutes !== m.minutes_draft,
    [m.minutes, m.minutes_draft],
  );

  if (m.status === "minuted") {
    return (
      <section className="flex flex-col gap-2">
        <SectionTitle aside={<span className="text-[12px] font-semibold">{t("work.governance.minutesApproved")}</span>}>
          {t("work.governance.minutes")}
        </SectionTitle>
        <div className="text-[13px]">
          <PageMarkdown text={m.minutes ?? ""} compact />
        </div>
        <p className="m-0 border-t border-hair pt-2 text-[12px] text-muted">
          {t("work.governance.approvedBy", {
            name: m.minutes_approved_by ?? "—",
            date: m.minutes_approved_at ? new Date(m.minutes_approved_at).toLocaleString(loc()) : "—",
          })}
          <br />
          <span className="font-mono break-all">SHA-256 {m.minutes_hash}</span>
        </p>
      </section>
    );
  }
  const editable = m.can_decide && m.status === "held";
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle
        aside={changedFromDraft && <span className="text-[12px] text-muted">{t("work.governance.draftEdited")}</span>}
      >
        {t("work.governance.minutes")}
      </SectionTitle>
      {!editable ? (
        <>
          <p className="m-0 text-[12.5px] text-muted">{t("work.governance.minutesDraftInfo")}</p>
          <div className="max-h-72 overflow-auto border-l-2 border-hair pl-3 text-[12.5px] text-muted">
            <PageMarkdown text={m.minutes_draft} compact />
          </div>
        </>
      ) : (
        <>
          {missing.length > 0 && (
            <p className="m-0 text-[12.5px] font-semibold text-danger" data-testid="verbale-vecchio">
              {t("governance.sedute.minutes.missing", { count: missing.length, items: itemNames(missing) })}
            </p>
          )}
          <textarea
            className="field min-h-[300px] text-[12.5px] leading-relaxed"
            aria-label={t("work.governance.minutesAria")}
            value={text}
            onChange={(e) => setEdited({ text: e.target.value, basis })}
          />
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={save.isPending || !dirty} onClick={() => save.mutate()}>
              {t("work.governance.saveDraft")}
            </button>
            <button className="btn" onClick={regenerate}>
              {t("work.governance.regenerate")}
            </button>
            {m.can_approve && (
              <ApproveMinutes
                m={m}
                missing={missing}
                busy={approve.isPending}
                onRegenerate={regenerate}
                onApprove={() => approve.mutate()}
              />
            )}
          </div>
          {!m.can_approve && (
            <p className="m-0 text-[12px] text-muted">
              {m.chair
                ? t("work.governance.chairApprovesNamed", { chair: m.chair })
                : t("work.governance.chairApproves")}
            </p>
          )}
          <ErrorNote error={save.error ?? approve.error} />
        </>
      )}
    </section>
  );
}
