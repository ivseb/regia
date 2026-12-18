// Certificazione del rilascio: il fascicolo del change in Regia (sezione «Change»). Classe, rischio, modello,
// finestra, rollback, autorizzazione (chi, per quale via, quando), decisione dell'organo con le condizioni,
// verifiche dopo il rilascio e consegna. Dati: ChangeFile (internal/modules/devsecops/certification_change.go).
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { ChangeFile } from "../releasesApi";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { fmtDate, fmtDateTime } from "../i18n/format";

function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid min-w-0 grid-cols-[minmax(0,9rem)_minmax(0,1fr)] gap-x-3 border-b border-hair py-1">
      <dt className="text-muted">{label}</dt>
      <dd className="m-0 min-w-0 break-words">{children}</dd>
    </div>
  );
}

const DECISION: Record<string, Key> = {
  approved: "releases.certificazione.fascicolo.dec.approved",
  approved_with_conditions: "releases.certificazione.fascicolo.dec.approved_with_conditions",
  rejected: "releases.certificazione.fascicolo.dec.rejected",
  deferred: "releases.certificazione.fascicolo.dec.deferred",
  skipped: "releases.certificazione.fascicolo.dec.skipped",
  pending: "releases.certificazione.fascicolo.dec.pending",
  cancelled: "releases.certificazione.fascicolo.dec.cancelled",
  informational: "releases.certificazione.fascicolo.dec.informational",
};
const CHECK: Record<string, Key> = {
  da_fare: "releases.certificazione.fascicolo.check.da_fare",
  ok: "releases.certificazione.fascicolo.check.ok",
  ko: "releases.certificazione.fascicolo.check.ko",
  non_applicabile: "releases.certificazione.fascicolo.check.non_applicabile",
};

const VIA: Record<string, Key> = {
  standard: "releases.certificazione.fascicolo.via.standard",
  responsabile: "releases.certificazione.fascicolo.via.responsabile",
  cab: "releases.certificazione.fascicolo.via.cab",
  cab_ristretto: "releases.certificazione.fascicolo.via.cab_ristretto",
  esterno: "releases.certificazione.fascicolo.via.esterno",
};

/** La via dell'autorizzazione nella lingua corrente (il testo italiano del server è solo il ripiego). */
function viaText(t: ReturnType<typeof useT>, a: NonNullable<ChangeFile["authorization"]>): string {
  const base = VIA[a.via] ? t(VIA[a.via]) : a.via_text;
  return a.via === "standard" && a.ref ? `${base} ${a.ref}` : base;
}

export function ChangeFascicolo({ f }: { f: ChangeFile }) {
  const t = useT();
  const dec = (d: string) => (DECISION[d] ? t(DECISION[d]) : d);
  const risk = [
    f.risk,
    f.impact && t("releases.certificazione.fascicolo.impatto", { v: f.impact }),
    f.exposure && t("releases.certificazione.fascicolo.esposizione", { v: f.exposure }),
  ].filter(Boolean);
  const people = [
    f.change_manager && t("releases.certificazione.fascicolo.changeManager", { who: f.change_manager }),
    f.application_owner && t("releases.certificazione.fascicolo.appOwner", { who: f.application_owner }),
    f.operations_owner && t("releases.certificazione.fascicolo.opsOwner", { who: f.operations_owner }),
  ].filter(Boolean);
  return (
    <>
      <Line label={t("releases.certificazione.fascicolo.elemento")}>
        <Link to="/e/$key" params={{ key: f.key }} className="font-mono">
          {f.key}
        </Link>{" "}
        <span className="text-muted">· {f.state}</span>
      </Line>
      {f.class && <Line label={t("releases.certificazione.fascicolo.classe")}>{f.class}</Line>}
      {risk.length > 0 && <Line label={t("releases.certificazione.fascicolo.rischio")}>{risk.join(" · ")}</Line>}
      {f.model && (
        <Line label={t("releases.certificazione.fascicolo.modello")}>
          <span className="font-mono">{f.model}</span>
        </Line>
      )}
      {(f.window_start || f.window_end) && (
        <Line label={t("releases.certificazione.fascicolo.finestra")}>
          {t("releases.certificazione.sn.finestra", {
            from: fmtDateTime(f.window_start),
            to: fmtDateTime(f.window_end),
          })}
        </Line>
      )}
      {f.rollback && <Line label={t("releases.certificazione.fascicolo.rollback")}>{f.rollback}</Line>}
      {people.length > 0 && (
        <Line label={t("releases.certificazione.fascicolo.responsabili")}>{people.join(" · ")}</Line>
      )}
      <Line label={t("releases.certificazione.fascicolo.autorizzazione")}>
        {f.authorization ? (
          <>
            {t("releases.certificazione.fascicolo.autorizzatoDa", { via: viaText(t, f.authorization) })}
            {f.authorization.by && <> · {f.authorization.by}</>}
            {f.authorization.at && <> · {fmtDate(f.authorization.at)}</>}
          </>
        ) : (
          <span className="text-muted">{t("releases.certificazione.fascicolo.nonAutorizzato")}</span>
        )}
      </Line>
      {f.decisions.length > 0 && (
        <Line label={t("releases.certificazione.fascicolo.decisioni")}>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {f.decisions.map((r, i) => (
              <li key={i}>
                <span className="font-semibold">{r.stage}</span>{" "}
                <span className="text-muted">
                  · {dec(r.status)}
                  {r.closed_at ? ` · ${fmtDate(r.closed_at)}` : ""}
                </span>
                <ul className="m-0 list-none p-0 pl-3">
                  {r.steps.map((st, j) => (
                    <li key={j}>
                      {st.approver}: {dec(st.decision)}
                      {st.decided_by && ` · ${st.decided_by}`}
                      {st.meeting_at &&
                        ` · ${t("releases.certificazione.fascicolo.inSeduta", { when: fmtDate(st.meeting_at) })}`}
                      {st.comment && <span className="text-muted"> · {st.comment}</span>}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        </Line>
      )}
      {f.meetings.length > 0 && (
        <Line label={t("releases.certificazione.fascicolo.sedute")}>
          <ul className="m-0 list-none p-0">
            {f.meetings.map((m, i) => (
              <li key={i}>
                {m.body} · {fmtDate(m.at)}
                {m.outcome && ` · ${dec(m.outcome)}`}
                {m.note && <span className="text-muted"> · {m.note}</span>}
              </li>
            ))}
          </ul>
        </Line>
      )}
      {f.conditions.length > 0 && (
        <Line label={t("releases.certificazione.fascicolo.condizioni")}>
          <ul className="m-0 list-none p-0">
            {f.conditions.map((c, i) => (
              <li key={i}>
                <span className={c.status === "open" ? "font-semibold text-danger" : "text-ok"}>
                  {c.status === "open"
                    ? t("releases.certificazione.fascicolo.condAperta")
                    : t("releases.certificazione.fascicolo.condSoddisfatta")}
                </span>{" "}
                {c.text}
                {c.owner && <span className="text-muted"> · {c.owner}</span>}
                {c.due && (
                  <span className="text-muted">
                    {" "}
                    · {t("releases.certificazione.fascicolo.entro", { when: fmtDate(c.due) })}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </Line>
      )}
      {f.verifications.length > 0 && (
        <Line label={t("releases.certificazione.fascicolo.verifiche")}>
          <ul className="m-0 list-none p-0">
            {f.verifications.map((v, i) => (
              <li key={i}>
                {v.item} ·{" "}
                <span className={v.outcome === "ko" ? "font-semibold text-danger" : ""}>
                  {CHECK[v.outcome] ? t(CHECK[v.outcome]) : v.outcome}
                </span>
                {v.note && <span className="text-muted"> · {v.note}</span>}
              </li>
            ))}
          </ul>
        </Line>
      )}
      {f.outcome && <Line label={t("releases.certificazione.fascicolo.esito")}>{f.outcome}</Line>}
      {f.rolled_back && (
        <Line label={t("releases.certificazione.fascicolo.rollbackEseguito")}>
          {t("releases.certificazione.fascicolo.si")}
        </Line>
      )}
      {f.handover && (
        <Line label={t("releases.certificazione.fascicolo.consegna")}>
          {fmtDate(f.handover.at)}
          {f.handover.by && ` · ${f.handover.by}`}
        </Line>
      )}
    </>
  );
}
