import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { date } from "../../components/ui";
import { campagnaApi, type Fascia } from "../../api/campagnaApi";

/**
 * La fascia della campagna nel portale: «Campagna 2027: raccolta idee fino al 31/10». Mostra la scadenza del gruppo
 * della persona, se c'è, altrimenti quella generale. Non porta nient'altro: il richiedente non vede il portafoglio.
 */
export function CampagnaFascia() {
  const t = useT();
  const q = useQuery({
    queryKey: ["campagne", "corrente"],
    queryFn: campagnaApi.current,
    staleTime: 60_000,
    retry: false,
  });
  const f = q.data?.campaign;
  if (!f) return null;
  return (
    <aside
      aria-label={t("campaign.fascia.etichetta")}
      className="flex flex-col gap-0.5 border-l-4 border-accent bg-hair/30 px-3 py-2"
      data-testid="fascia-campagna"
    >
      <p className="m-0 text-[14px]">
        <span className="font-semibold">{t("campaign.fascia.titolo", { title: f.title })}</span>
        {f.phase && (
          <>
            {": "}
            {f.phase.ends_on
              ? t("campaign.fascia.stageUntil", { phase: f.phase.label, until: date(f.phase.ends_on) })
              : f.phase.label}
          </>
        )}
      </p>
      {f.submissions && <Period period={f.submissions} />}
      {f.deadline && (
        <p className="m-0 text-[13px]" data-testid="fascia-scadenza">
          {f.group_value
            ? f.deadline.group_value
              ? t("campaign.fascia.deadlineGroup", {
                  group: f.group_label,
                  phase: f.deadline.phase_label,
                  due: date(f.deadline.due_on),
                })
              : t("campaign.fascia.scadenza", { phase: f.deadline.phase_label, due: date(f.deadline.due_on) })
            : t("campaign.fascia.scadenza", { phase: f.deadline.phase_label, due: date(f.deadline.due_on) })}
          {f.deadline.note ? ` · ${f.deadline.note}` : ""}
        </p>
      )}
      {f.group_value && !f.deadline?.group_value && (
        <p className="m-0 text-[12.5px] text-muted">{t("campaign.fascia.gruppo", { group: f.group_label })}</p>
      )}
    </aside>
  );
}

/** Quando si inviano le richieste: chi scrive fuori dal periodo sa che la sua resta in bozza. */
function Period({ period }: { period: NonNullable<Fascia["submissions"]> }) {
  const t = useT();
  const { starts_on: from, ends_on: to, closed } = period;
  const early = closed && from && from > new Date().toISOString().slice(0, 10);
  return (
    <p className={`m-0 text-[13px] ${closed ? "font-semibold" : ""}`} data-testid="fascia-invii">
      {early
        ? t("campaign.fascia.sendFrom", { from: date(from) })
        : closed && to
          ? t("campaign.fascia.sendEnded", { to: date(to) })
          : to && t("campaign.fascia.sendUntil", { to: date(to) })}
    </p>
  );
}
