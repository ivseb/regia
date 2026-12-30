import { ScopePanel } from "../change/ScopePanel";
import { useFilteredPages } from "../../components/Pages";
import { useEffect } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import type { ChangeView } from "../../api/changeApi";
import { PageHeader, useMe } from "../../shell";
import { pathOn } from "../../modules";
import { ErrorNote, Loading } from "../../components/ui";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";

type CabTask = {
  meeting: string;
  body: string;
  at: string;
  key: string;
  title: string;
  purpose: string;
  outcome: string;
  version?: string;
};
type CabFileData = {
  version: string;
  previous?: string;
  reviewed_at?: string;
  changed?: ("window" | "change" | "owners" | "checks" | "releases")[];
  change: ChangeView;
  sessions: CabTask[];
  references?: string[];
  conflicts: { message: string }[];
  releases: {
    tests?: number;
    passed: number;
    acceptance: number;
    signed: number;
    attested: number;
    id: string;
    service: string;
    environment: string;
    version: string;
    digest: string;
    commit: string;
    current: string;
    replaced: boolean;
    planned: boolean;
    proofs: { valid: number; review: number; missing: number; blocked: number; latest_at?: string };
  }[];
};

export function CabInbox() {
  const t = useT();
  const me = useMe();
  const q = useQuery({
    queryKey: ["cab-inbox", me.data?.active_tenant?.member_id],
    enabled:
      !!me.data &&
      pathOn(me.data, "/change/cab") &&
      me.data.active_tenant?.permissions.some((p) => p === "*" || p === "element.read"),
    queryFn: () => call<{ items: CabTask[] }>("GET", "/devsecops/cab/inbox"),
  });
  const page = useFilteredPages(q.data?.items ?? [], (x) => [x.title, x.key, x.body, fmtDateTime(x.at)], 12);
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data?.items.length) return null;
  return (
    <section className="flex flex-col gap-2 border-l-2 border-accent pl-3" data-testid="cab-inbox">
      <strong>{t("releases.desk.inbox")}</strong>
      {page.controls}
      {page.items.map((x) => (
        <div key={x.meeting + x.key} className="flex flex-wrap gap-2 text-sm [overflow-wrap:anywhere]">
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/dossier/$ref"
            params={{ ref: x.key }}
          >
            {x.key} · {x.title}
          </Link>
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/meetings/$id"
            params={{ id: x.meeting }}
          >
            {x.body} · {fmtDateTime(x.at)}
          </Link>
        </div>
      ))}
    </section>
  );
}

export function CabFile() {
  const { ref } = useParams({ from: "/change/cab/dossier/$ref" });
  const t = useT();
  return (
    <>
      <PageHeader path={t("releases.desk.cab")} title={t("releases.desk.file") + " · " + ref} />
      <div className="flex max-w-5xl flex-col gap-4 px-4 py-4 md:px-7">
        <Link className="touch-44 max-md:inline-flex max-md:items-center" to="/change/cab">
          {t("releases.desk.cab")}
        </Link>
        <CabEvidence reference={ref} />
      </div>
    </>
  );
}

export function CabEvidence({
  reference,
  onVersion,
  decided = false,
}: {
  reference: string;
  onVersion?: (version?: string) => void;
  decided?: boolean;
}) {
  const t = useT();
  const me = useMe();
  const qc = useQueryClient();
  const path = "/devsecops/cab/files/" + encodeURIComponent(reference);
  const q = useQuery({
    queryKey: ["cab-file", reference],
    queryFn: () => call<CabFileData>("GET", path),
    retry: false,
  });
  const review = useMutation({
    mutationFn: (version: string) => call("POST", path + "/review", { version }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["cab-file", reference] }),
  });
  useEffect(
    () => onVersion?.(q.error || q.isFetching || q.data?.change.scope?.review ? undefined : q.data?.version),
    [q.data?.version, q.data?.change.scope?.review, q.error, q.isFetching, onVersion],
  );
  const x = q.data;
  if (q.isPending) return <Loading rows={2} />;
  if (!x || q.error) return <ErrorNote error={q.error} />;
  const c = x.change;
  const releases = pathOn(me.data, "/releases");
  const pending = c.conditions.filter((cond) => cond.status === "open");
  return (
    <section
      className="flex min-w-0 flex-col gap-3 rounded-lg border border-hair bg-sel/30 p-4 text-sm [overflow-wrap:anywhere]"
      data-testid="cab-evidence"
      data-version={x.version}
    >
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        {!onVersion && (
          <Link
            to="/e/$key"
            params={{ key: c.key }}
            className="touch-44 max-md:inline-flex max-md:items-center text-base font-bold"
          >
            {c.key} · {c.title}
          </Link>
        )}
        <span className="text-muted">
          {t("releases.desk.version")} <code>{x.version.slice(0, 12)}</code>
        </span>
      </div>
      {c.scope && <ScopePanel c={c} cab />}
      <div className="grid gap-3 sm:grid-cols-2">
        <div>
          <b>{t("releases.desk.change")}</b>
          <div>
            {[c.number, c.class, c.state, c.outcome, c.risk && t("releases.desk.risk", { risk: c.risk }), c.model]
              .filter(Boolean)
              .join(" · ")}
          </div>
          {c.authorization && (
            <div>
              {c.authorization.via_text} · {c.authorization.by} {c.authorization.at && fmtDateTime(c.authorization.at)}
            </div>
          )}
        </div>
        <div>
          <b>{t("releases.desk.owners")}</b>
          <div>
            {t("scale.who")} · {c.change_manager || t("scale.unspecified")}
          </div>
          <div>
            {t("scale.appOwner")} · {c.application_owner || t("scale.unspecified")}
          </div>
          <div>
            {t("scale.opsOwner")} · {c.operations_owner || t("scale.unspecified")}
          </div>
          <div>
            {t("releases.desk.window")} · {c.window_start ? fmtDateTime(c.window_start) : t("releases.desk.unknown")}
            {c.window_end && " – " + fmtDateTime(c.window_end)}
          </div>
        </div>
      </div>
      {!onVersion && <div className="font-semibold">{t("scale.exam")}</div>}
      <div>
        <b>{t("change.rollbackPlan")}</b> · {c.rollback || t("releases.desk.unknown")}
      </div>
      {!!x.references?.length && (
        <div>
          {t("releases.desk.references")} · {x.references.join(" · ")}
        </div>
      )}
      {x.conflicts.map((f, i) => (
        <div className="text-flag" key={i}>
          {f.message}
        </div>
      ))}
      {pending.map((p, i) => (
        <div className="text-flag" key={i}>
          {[p.text, p.owner, p.due].filter(Boolean).join(" · ")}
        </div>
      ))}
      <div>
        <b>
          {t("releases.desk.checks")} · {x.releases.length}
        </b>
        {!x.releases.length && <div className="text-muted">{t("change.noReleases")}</div>}
        {x.releases.map((r) => (
          <div key={r.id} className="mt-1 flex flex-col gap-1 border-t border-hair py-2">
            <strong>
              {r.service} · {r.version} · {r.environment}
            </strong>
            {r.current && (
              <span className={r.replaced ? "text-flag" : ""}>
                {t("releases.desk.now", { service: r.environment, version: r.current })}
              </span>
            )}
            {r.replaced && <span className="text-flag">{t("releases.desk.recheck")}</span>}
            {/* Un rilascio solo pianificato non ha ancora una versione da provare: che manchino i test conta quando è arrivato. */}
            {r.tests !== undefined && (!r.planned || !!r.tests || !!r.acceptance) && (
              <div className={r.tests !== r.passed || r.signed !== r.acceptance ? "text-flag" : "text-muted"}>
                {[
                  r.tests
                    ? t("releases.desk.tests", { passed: r.passed, all: r.tests })
                    : !r.planned && t("releases.desk.noTests"),
                  !!r.acceptance && t("releases.desk.uat", { signed: r.signed, all: r.acceptance }),
                  !r.planned && t("releases.desk.attested", { count: r.attested }),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </div>
            )}
            {r.planned ? (
              <span>{t("releases.desk.planned")}</span>
            ) : (
              <>
                <span className="font-mono text-xs">{r.digest || r.commit || t("releases.desk.noArtifact")}</span>
                <span className={r.proofs.review || r.proofs.missing || r.proofs.blocked ? "text-flag" : "text-muted"}>
                  {t("releases.desk.summary", {
                    valid: r.proofs.valid,
                    review: r.proofs.review,
                    missing: r.proofs.missing,
                    blocked: r.proofs.blocked,
                  })}
                  {r.proofs.latest_at && " · " + fmtDateTime(r.proofs.latest_at)}
                </span>
              </>
            )}
            {releases && (
              <Link
                className="touch-44 max-md:inline-flex max-md:items-center"
                to="/releases/$id"
                params={{ id: r.id }}
                hash={r.planned ? undefined : "artifact-evidence"}
              >
                {t("releases.desk.original")}
              </Link>
            )}
          </div>
        ))}
      </div>
      {x.sessions.map((m) => (
        <div key={m.meeting}>
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/meetings/$id"
            params={{ id: m.meeting }}
          >
            {m.body} · {fmtDateTime(m.at)}
          </Link>
          {m.version && (
            <span>
              {" "}
              · {t("releases.desk.decided")} <code>{m.version.slice(0, 12)}</code>
            </span>
          )}
        </div>
      ))}
      {(c.meetings ?? [])
        .filter((m) => m.note)
        .map((m, i) => (
          <div key={i}>
            {m.body} · {m.note}
          </div>
        ))}
      {x.reviewed_at && (
        <div role="status">
          {t("releases.desk.reviewAt", { at: fmtDateTime(x.reviewed_at) })}
          {!!x.changed?.length && (
            <b className="block text-flag">
              {t("releases.desk.changed")} · {x.changed.map((k) => t(`releases.desk.${k}`)).join(", ")}
            </b>
          )}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {!decided && x.previous !== x.version && (
          <button className="btn" disabled={review.isPending} onClick={() => review.mutate(x.version)}>
            {t("releases.desk.review")}
          </button>
        )}
        <button className="btn" disabled={q.isFetching} onClick={() => q.refetch()}>
          {t("releases.desk.refresh")}
        </button>
        {onVersion && (
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/change/cab/dossier/$ref"
            params={{ ref: c.key }}
          >
            {t("releases.desk.file")}
          </Link>
        )}
      </div>
      <ErrorNote error={review.error} />
    </section>
  );
}
