// Quando esce il rilascio, con quale change, e il piano che la pipeline non ha ancora dichiarato.
import { environmentName } from "../../components/environments";
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { releasesApi, type ReleaseDetail } from "../../api/releasesApi";
import { changeLabel } from "./releaseNotes";
import { ErrorNote, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ReleaseWindow } from "./ReleaseWindow";
import { fmtDateTime } from "../../i18n/format";
import { ChangeRequestLink } from "../change/ChangeRequestLink";
import { LinkChange } from "./FixRelease";
import { useMe } from "../../shell";
import { moduleOn, pathOn } from "../../modules";

export function ChangeLine({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const r = d.release;
  const me = useMe();
  if (!r.change || !pathOn(me.data, "/change/calendar")) return null;
  return (
    <>
      <p className="m-0 text-[13px]">
        {/* Quando il numero della change è la chiave della richiesta (change legata per chiave),
            si mostra una volta sola, come link alla richiesta. */}
        {((d.can_link_request && !r.change.element_key) || r.change.request_key !== r.change.number) && (
          <span className="font-mono">{r.change.number}</span>
        )}
        {r.change.request_key && !d.can_link_request && (
          <>
            {r.change.request_key !== r.change.number && " · "}
            <Link to="/e/$key" params={{ key: r.change.request_key }}>
              {r.change.request_key} {r.change.request_title}
            </Link>
          </>
        )}
        {r.change.element_key && (
          <>
            {(!d.can_link_request || r.change.request_key !== r.change.number) && " · "}
            <Link to="/e/$key" params={{ key: r.change.element_key }} data-testid="link-change-elemento">
              {t("releases.pianificato.passo.open_change", { numero: r.change.element_key })}
            </Link>
          </>
        )}
        {" · "}
        <Link to="/change/$number/certification" params={{ number: r.change.number }} data-testid="link-certificazione">
          {t("releases.certificazione")}
        </Link>
      </p>
      {/* Chi lavora sulla richiesta (o il release manager) collega qui il change del rilascio. */}
      {moduleOn(me.data, "demand") && d.can_link_request && (
        <ChangeRequestLink
          number={r.change.number}
          request={r.change.request_key ? { key: r.change.request_key, title: r.change.request_title ?? "" } : null}
          canLink
          className="text-[13px]"
        />
      )}
      {/* Il change sbagliato si cambia anche a rilascio uscito (release_void.go). */}
      {d.can_set_change && <LinkChange releaseId={d.release.id} has current={r.change.number} />}
    </>
  );
}

/** «Quando esce»: la finestra con data e ora, dal change o dal piano; senza, dice come scriverla. */
export function ScheduledWindowLine({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const open = d.plan?.status === "planned";
  const change = d.release.change;
  if (!d.scheduled_window && !open) return null;
  return (
    <p className="m-0 text-[14px]" data-testid="finestra-quando">
      <span className="label mr-2">{t("releases.finestra.etichetta")}</span>
      {d.scheduled_window ? (
        <ReleaseWindow f={d.scheduled_window} change={change?.number} className="tabular" />
      ) : (
        <span className="text-muted">
          {change?.element_key ? (
            <>
              {t("releases.finestra.no_change_request", { change: changeLabel(change) })}{" "}
              <Link to="/e/$key" params={{ key: change.element_key }} data-testid="compila-finestra-change">
                {t("releases.finestra.fill_in_change")}
              </Link>
            </>
          ) : d.can_manage ? (
            t("releases.finestra.no_change")
          ) : (
            t("releases.finestra.nessuna")
          )}
        </span>
      )}
    </p>
  );
}

/** Il rilascio pianificato che la pipeline non ha ancora dichiarato (o annullato). */
export function PlanBody({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const qc = useQueryClient();
  const p = d.plan!;
  const [cancelling, setCancelling] = useState(false);
  const [reason, setReason] = useState("");
  const cancel = useMutation({
    mutationFn: () => releasesApi.cancelPlan(p.id, reason.trim()),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      setCancelling(false);
    },
  });
  const where = p.application ?? p.space ?? "";
  return (
    <section className="flex flex-col gap-1.5" aria-label={t("releases.dettagli")} data-testid="rilascio-pianificato">
      <p className="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[14px]">
        <span className={p.status === "cancelled" ? "text-muted line-through" : "font-semibold text-accent"}>
          {p.status === "cancelled" ? t("releases.manage.stato.cancelled") : t("releases.manage.stato.planned")}
        </span>
        <span className={p.production ? "font-semibold" : "text-muted"}>{environmentName(p.environment)}</span>
        <span className="tabular">
          {p.planned_for ? t("releases.manage.previsto", { data: date(p.planned_for) }) : t("releases.manage.no_date")}
        </span>
        {where && <span className="text-muted">{where}</span>}
      </p>
      <ScheduledWindowLine d={d} />
      <p className="m-0 text-[13px] text-muted">
        {p.created_by
          ? t("releases.manage.planned_by", { nome: p.created_by, quando: fmtDateTime(p.created_at) })
          : t("releases.manage.planned_on", { quando: fmtDateTime(p.created_at) })}
      </p>
      {p.asset && (
        <p className="m-0 text-[13.5px]">
          <Link to="/releases" search={{ release: p.change?.id }}>
            {t("panels.rel.part_of", { asset: p.asset.title })}
          </Link>
        </p>
      )}
      <ChangeLine d={d} />
      {/* Senza change lo dice già il «Prossimo passo»; qui solo se il riquadro non c'è. */}
      {!d.release.change && !d.next && (
        <p className="m-0 text-[13px] text-flag">{t("releases.pianificato.no_change")}</p>
      )}
      {p.status === "planned" && (
        <p className="m-0 max-w-3xl text-[13px] text-muted">
          {t("releases.manage.hook", { versione: p.version, ambiente: environmentName(p.environment) })}
        </p>
      )}
      {p.status === "cancelled" && (
        <p className="m-0 text-[13px]">
          {t("releases.manage.cancelled_by", {
            nome: p.cancelled_by ?? "—",
            quando: p.cancelled_at ? fmtDateTime(p.cancelled_at) : "",
            motivo: p.cancel_reason ?? "",
          })}
        </p>
      )}
      {p.status === "planned" && d.can_manage && !cancelling && (
        <button
          type="button"
          className="self-start text-[12.5px] text-muted underline"
          onClick={() => setCancelling(true)}
        >
          {t("releases.manage.annulla")}
        </button>
      )}
      {cancelling && (
        <form
          className="flex max-w-2xl flex-wrap items-end gap-2"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            cancel.mutate();
          }}
        >
          <label className="flex min-w-[260px] flex-1 flex-col gap-1">
            <span className="label">{t("releases.manage.cancel_reason")}</span>
            <input
              className="field"
              required
              maxLength={1000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button className="btn" disabled={!reason.trim() || cancel.isPending}>
            {t("releases.manage.cancel_confirm")}
          </button>
          <button type="button" className="btn" onClick={() => setCancelling(false)}>
            {t("selectors.annulla")}
          </button>
          <div className="basis-full">
            <ErrorNote error={cancel.error} />
          </div>
        </form>
      )}
    </section>
  );
}
