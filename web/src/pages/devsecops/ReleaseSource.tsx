// Da dove arriva il rilascio.
import { environmentName } from "../../components/environments";
import { type ReleaseDetail } from "../../api/releasesApi";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { LinkChange } from "./FixRelease";
import { ManualNote } from "./PlannedRelease";

/**
 * Da dove arriva il rilascio (difetto 5 della verifica): chi l'ha portato in produzione e con quale
 * esecuzione, il change nello strumento esterno, e cosa è solo dichiarato dalla pipeline.
 */
export function Provenance({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const r = d.release;
  const declared = r.requested_by || r.approved_by;
  return (
    <section
      className="flex max-w-3xl flex-col gap-1 border-l-2 border-rule pl-3 text-[13px]"
      aria-label={t("releases.manage.source.titolo")}
      data-testid="provenienza-rilascio"
    >
      <p className="m-0 font-semibold">{t("releases.manage.source.titolo")}</p>
      {r.manual ? (
        <>
          <p className="m-0">
            {t("releases.pianificato.source_manual", {
              ambiente: environmentName(r.environment),
              data: fmtDateTime(r.at),
            })}
          </p>
          <ManualNote m={r.manual} className="m-0 block font-semibold text-flag" />
        </>
      ) : (
        <p className="m-0">
          {r.environment
            ? t("releases.manage.source.pipeline", { ambiente: environmentName(r.environment), data: date(r.at) })
            : t("environments.pubblicata.source", { data: date(r.at) })}
          {r.received_by ? ` ${t("releases.manage.source.sent_by", { nome: r.received_by })}` : ""}
        </p>
      )}
      {(r.release_url || r.pull_request || d.change_url) && (
        <p className="m-0 flex flex-wrap gap-x-4 gap-y-1">
          {r.release_url && (
            <a href={r.release_url} target="_blank" rel="noopener noreferrer">
              {t("releases.manage.source.esecuzione")}
            </a>
          )}
          {r.pull_request && (
            <a href={r.pull_request} target="_blank" rel="noopener noreferrer">
              {t("releases.manage.source.pull_request")}
            </a>
          )}
          {d.change_url && r.change && (
            <a href={d.change_url} target="_blank" rel="noopener noreferrer" data-testid="change-esterno">
              {t("releases.manage.source.change_external", { numero: r.change.number })}
            </a>
          )}
        </p>
      )}
      {declared && (
        <p className="m-0 text-muted">
          {t("releases.manage.source.stated", {
            richiesto: r.requested_by ?? "—",
            approvato: r.approved_by ?? "—",
            quando: r.approved_at ? date(r.approved_at) : "—",
          })}
        </p>
      )}
      {!r.change && (
        <p className="m-0 text-muted">
          {t(r.manual ? "releases.pianificato.no_change_manually" : "releases.manage.source.no_change")}
        </p>
      )}
      {!r.change && d.can_set_change && <LinkChange releaseId={r.id} has={false} />}
      {d.plan && (
        <p className="m-0 text-muted">
          {t("releases.manage.source.da_piano", {
            nome: d.plan.created_by ?? "—",
            quando: d.plan.attached_at ? fmtDateTime(d.plan.attached_at) : "",
          })}
        </p>
      )}
    </section>
  );
}
