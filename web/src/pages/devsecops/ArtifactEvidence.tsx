import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { artifactEvidenceApi, type EvidenceKey, type EvidenceItem } from "../../api/artifactEvidenceApi";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { ErrorNote } from "../../components/ui";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { ArtifactEvidenceForm, ArtifactIdentity, type EvidenceEdit } from "./ArtifactEvidenceForm";

export function ArtifactEvidence({
  service,
  version,
  digest,
  commit,
  anchor,
}: {
  service: string;
  version: string;
  digest?: string | null;
  commit?: string | null;
  anchor?: boolean;
}) {
  const t = useT();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const visible =
    !!service &&
    !!version &&
    featureOn(me, "releases") &&
    (perms.includes("*") || (perms.includes("vuln.read") && perms.includes("element.read")));
  const [open, setOpen] = useState(!!anchor && location.hash === "#artifact-evidence");
  const [edit, setEdit] = useState<EvidenceEdit>();
  const [last, setLast] = useState("");
  const qc = useQueryClient();
  const identity = { service, version, digest: digest ?? "", commit: commit ?? "" };
  const q = useQuery({
    queryKey: ["artifact-evidence", identity],
    queryFn: () => artifactEvidenceApi.view(identity),
    enabled: visible && open,
    retry: false,
    refetchInterval: (query) => (open && query.state.data?.items.some((i) => i.state === "waived") ? 60_000 : false),
  });
  const d = q.data;
  if (!visible) return null;
  const older = d?.items.filter((i) => i.state === "superseded") ?? [];
  const row = (i: EvidenceItem) => (
    <article
      key={i.id}
      className="flex min-w-0 flex-col gap-1 border-t border-hair py-2 [overflow-wrap:anywhere]"
      data-testid={"artifact-" + i.state}
    >
      <div className="flex flex-wrap gap-x-3">
        <strong>
          {t(`proof.${i.phase || i.kind}`)} · {i.source}
          {i.rule_version && " v" + i.rule_version}
        </strong>
        <span>{i.outcome === "received" ? t("proof.arrived") : t(`proof.${i.outcome}`)}</span>
        <strong className={i.state === "blocked" ? "text-danger" : i.state === "valid" ? "text-ok" : "text-flag"}>
          {t(`proof.${i.state}`)}
        </strong>
      </div>
      <span>
        {fmtDateTime(i.observed_at)} · {i.author && i.author + " · "}
        {i.reference.startsWith("https://") ? (
          <a href={i.reference} target="_blank" rel="noreferrer">
            {i.reference}
          </a>
        ) : (
          i.reference
        )}
      </span>
      {i.details?.map((code) => (
        <span key={code} className="text-flag">
          {t(`proof.details.${code}`)}
        </span>
      ))}
      <details>
        <summary className="cursor-pointer">
          {t("proof.evidenceId")} · {i.id}
        </summary>
        <ArtifactIdentity value={i} />
        {i.spec_hash && <code>SHA-256 · {i.spec_hash}</code>}
      </details>
      {i.exceptions?.map((ex) => (
        <p key={ex.id} className="m-0 text-muted">
          {(!ex.active || i.state !== "waived") && t("proof.expired") + " · "}
          {t("proof.exception", { who: ex.owner, until: fmtDateTime(ex.valid_until) })} · {ex.reason} · {ex.decided_by}{" "}
          · {fmtDateTime(ex.decided_at)}
        </p>
      ))}
      {d?.can_waive && i.kind === "api" && i.state === "blocked" && (
        <button className="btn self-start" type="button" onClick={() => setEdit({ mode: "waiver", item: i })}>
          {t("proof.waive")}
        </button>
      )}
    </article>
  );
  return (
    <details
      className="w-full min-w-0 basis-full text-[14px]"
      data-testid="artifact-evidence"
      id={anchor ? "artifact-evidence" : undefined}
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary className="cursor-pointer py-2 font-semibold">
        {t("proof.title")} · {version}
      </summary>
      {open && (
        <div className="flex min-w-0 flex-col gap-2">
          <ErrorNote error={q.error} />
          {q.isPending && <span role="status">{t("proof.loading")}</span>}
          {d && (
            <>
              <ArtifactIdentity value={d.key} />
              <span className="text-muted">{t("proof.description")}</span>
              <strong>{t("proof.summary", d.summary)}</strong>
              {featureOn(me, "inventory") && <ServiceExposure identity={d.key} />}
              {!!d.missing.length && (
                <span>
                  {t("proof.missing")} · {d.missing.map((k) => t(`proof.${k}`)).join(", ")}
                </span>
              )}
              {d.truncated && <span className="text-flag">{t("proof.truncated")}</span>}
              <div className="flex flex-wrap gap-2">
                {d.can_add && (
                  <button type="button" className="btn" onClick={() => setEdit({ mode: "external" })}>
                    {t("proof.register")}
                  </button>
                )}
                {d.can_evaluate && (
                  <button type="button" className="btn" onClick={() => setEdit({ mode: "api" })}>
                    {t("proof.simulate")}
                  </button>
                )}
              </div>
              {edit && (
                <ArtifactEvidenceForm
                  identity={d.key}
                  edit={edit}
                  close={() => setEdit(undefined)}
                  done={(id) => {
                    setEdit(undefined);
                    setLast(id);
                    for (const key of ["artifact-evidence", "cab", "cab-file"])
                      void qc.invalidateQueries({ queryKey: [key] });
                  }}
                />
              )}
              {last && <span role="status">{t("proof.added")}</span>}
              {d.items.filter((i) => i.state !== "superseded").map(row)}
              {!!older.length && (
                <details>
                  <summary className="cursor-pointer">{t("proof.older", { count: older.length })}</summary>
                  {older.map(row)}
                </details>
              )}
            </>
          )}
        </div>
      )}
    </details>
  );
}

function ServiceExposure({ identity }: { identity: EvidenceKey }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["artifact-exposure", identity.service],
    queryFn: () => artifactEvidenceApi.exposure(identity.service),
  });
  if (!q.data?.items?.length) return <ErrorNote error={q.error} />;
  return (
    <section
      className="flex min-w-0 flex-col gap-1 border-l-2 border-rule pl-3 text-[13px]"
      data-testid="artifact-exposure"
    >
      <strong>{t("proof.exposure")}</strong>
      <span className="text-muted">{t("proof.exposureHint")}</span>
      {q.data.items.map((i) => (
        <div key={i.environment} className="flex min-w-0 flex-wrap gap-x-3 gap-y-1 [overflow-wrap:anywhere]">
          <strong>
            {i.environment} · {i.version}
          </strong>
          {(i.version !== identity.version || i.digest !== identity.digest) && (
            <span className="text-flag">{t("proof.differentVersion")}</span>
          )}
          {!i.reports ? (
            <span className="text-flag">{t("proof.noScan")}</span>
          ) : (
            <>
              {i.fresh < i.reports && <span className="text-flag">{t("proof.stale")}</span>}
              <span>CVE · {i.total}</span>
              {i.cves.map((cve) => (
                <Link key={cve} to="/devsecops/vulnerabilities" search={{ view: "cve", cve }}>
                  {cve}
                </Link>
              ))}
            </>
          )}
        </div>
      ))}
    </section>
  );
}
