import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { useT } from "../../i18n/react";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { Dialog } from "../../components/work-ui";

const url = "/devsecops/artifact-evidence";
const categories = ["test", "quality", "security", "sbom", "deployment"] as const;
const phases = ["design", "validation", "delivery"] as const;
type Phase = (typeof phases)[number];
type Category = (typeof categories)[number];
type EvidenceKey = { service: string; version: string; digest: string; commit: string };
type Exception = {
  id: string;
  owner: string;
  valid_until: string;
  reason: string;
  decided_by: string;
  decided_at: string;
  active: boolean;
};
type EvidenceItem = {
  id: string;
  kind: Category | "api";
  source: string;
  reference: string;
  outcome: "failed" | "passed" | "received" | "warning";
  state: "valid" | "different" | "waived" | "review" | "blocked" | "superseded";
  digest: string;
  commit: string;
  phase: Phase | "";
  rule_version: string;
  spec_hash: string;
  author: string;
  observed_at: string;
  details: ("path" | "format" | "paths" | "responses" | "operation" | "summary")[];
  exceptions?: Exception[];
};
type View = {
  key: EvidenceKey;
  items: EvidenceItem[];
  missing: (Category | Phase)[];
  summary: { valid: number; missing: number; review: number; blocked: number };
  can_add: boolean;
  can_evaluate: boolean;
  can_waive: boolean;
  truncated: boolean;
};
type Edit = { mode: "external" | "api" } | { mode: "waiver"; item: EvidenceItem };
const date = (d: string) => new Date(d).toLocaleString();

function Identity({ value }: { value: Partial<EvidenceKey> }) {
  return (
    <div className="flex min-w-0 flex-wrap gap-x-3 gap-y-1 font-mono text-[13px] [overflow-wrap:anywhere]">
      {value.version && <strong>{value.version}</strong>}
      {value.commit && <span>{value.commit}</span>}
      {value.digest && <span>{value.digest}</span>}
    </div>
  );
}

function example(version: string, valid: boolean) {
  return JSON.stringify(
    {
      openapi: "3.1.0",
      info: { title: "API", version },
      paths: {
        "/items": {
          get: {
            operationId: "listItems",
            summary: "List items",
            responses: valid ? { "200": { description: "OK" } } : undefined,
          },
        },
      },
    },
    null,
    2,
  );
}

function Record({
  identity,
  edit,
  close,
  done,
}: {
  identity: EvidenceKey;
  edit: Edit;
  close: () => void;
  done: (id: string) => void;
}) {
  const t = useT();
  const [reference, setReference] = useState("");
  const [kind, setKind] = useState<Category>("test");
  const [source, setSource] = useState("");
  const [sourceVersion, setVersion] = useState("");
  const [digest, setDigest] = useState("");
  const [commit, setCommit] = useState("");
  const [result, setResult] = useState("passed");
  const [when, setWhen] = useState("");
  const [phase, setPhase] = useState<Phase>("validation");
  const [rule, setRule] = useState("2");
  const [json, setJSON] = useState("");
  const [owner, setOwner] = useState("");
  const [reason, setReason] = useState("");
  const api = edit.mode === "api";
  let spec: unknown;
  if (api && json) {
    try {
      spec = JSON.parse(json);
    } catch {
      spec = undefined;
    }
  }
  const save = useMutation({
    mutationFn: () =>
      edit.mode === "waiver"
        ? call<{ id: string }>("POST", url + "/exceptions", {
            proof: edit.item.id,
            owner,
            reason,
            until: new Date(when).toISOString(),
          })
        : call<{ id: string }>(
            "POST",
            url,
            api
              ? { ...identity, kind: "api", reference, phase, rule_version: rule, specification: spec }
              : {
                  ...identity,
                  kind,
                  source,
                  source_version: sourceVersion,
                  source_commit: commit,
                  source_digest: digest,
                  reference,
                  outcome: result,
                  observed_at: new Date(when).toISOString(),
                },
          ),
    onSuccess: (res) => done(edit.mode === "waiver" ? edit.item.id : res.id),
  });
  const title = edit.mode === "waiver" ? t("proof.waive") : api ? t("proof.simulate") : t("proof.register");
  const disabled =
    edit.mode === "waiver"
      ? !owner || !when || reason.trim().length < 5
      : reference.trim().length < 3 || (api ? !spec : !when || !source.trim() || !sourceVersion);
  return (
    <Dialog title={title} onClose={close} wide>
      <form
        className="flex min-w-0 flex-col gap-3 text-left text-[14px]"
        onSubmit={(e) => {
          e.preventDefault();
          if (!disabled) save.mutate();
        }}
      >
        <Identity value={identity} />
        {edit.mode === "waiver" ? (
          <>
            <span>{t("proof.waiverHint")}</span>
            <strong className="[overflow-wrap:anywhere]">
              {edit.item.reference} · {edit.item.phase && t(`proof.${edit.item.phase}`)} · v{edit.item.rule_version}
            </strong>
            <label className="flex flex-col gap-1">
              {t("proof.owner")}
              <EntitySelect
                kind="member"
                aria-label={t("proof.owner")}
                className="field"
                value={owner}
                onChange={setOwner}
                noneLabel={t("proof.select")}
              />
            </label>
            <label className="flex flex-col gap-1">
              {t("proof.reason")}
              <textarea
                required
                minLength={5}
                maxLength={1000}
                className="field"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
          </>
        ) : (
          <>
            <label className="flex flex-col gap-1">
              {t("proof.ref")}
              <input
                className="field"
                required
                maxLength={500}
                value={reference}
                onChange={(e) => setReference(e.target.value)}
              />
              <span className="text-[13px] text-muted">{t("proof.refHint")}</span>
            </label>
            {api ? (
              <>
                <div className="grid gap-3 sm:grid-cols-2">
                  <label className="flex flex-col gap-1">
                    {t("proof.phase")}
                    <Select className="field" value={phase} onChange={(e) => setPhase(e.target.value as Phase)}>
                      {phases.map((k) => (
                        <option key={k} value={k}>
                          {t(`proof.${k}`)}
                        </option>
                      ))}
                    </Select>
                  </label>
                  <label className="flex flex-col gap-1">
                    {t("proof.rule")}
                    <Select className="field" value={rule} onChange={(e) => setRule(e.target.value)}>
                      <option value="1">{t("proof.v1")}</option>
                      <option value="2">{t("proof.v2")}</option>
                    </Select>
                  </label>
                </div>
                <span>{t("proof.rules")}</span>
                <div className="flex flex-wrap gap-2">
                  <button type="button" className="btn" onClick={() => setJSON(example(identity.version, true))}>
                    {t("proof.sample")}
                  </button>
                  <button type="button" className="btn" onClick={() => setJSON(example(identity.version, false))}>
                    {t("proof.invalidSample")}
                  </button>
                </div>
                <label className="flex flex-col gap-1">
                  {t("proof.specification")}
                  <textarea
                    required
                    className="field font-mono text-[13px]"
                    spellCheck={false}
                    rows={7}
                    value={json}
                    onChange={(e) => setJSON(e.target.value)}
                  />
                </label>
                {!!json && !spec && <span className="text-flag">{t("proof.badJson")}</span>}
                <span className="text-muted">{t("proof.privacy")}</span>
              </>
            ) : (
              <>
                <div className="grid gap-3 sm:grid-cols-2">
                  <label className="flex flex-col gap-1">
                    {t("proof.category")}
                    <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as Category)}>
                      {categories.map((k) => (
                        <option key={k} value={k}>
                          {t(`proof.${k}`)}
                        </option>
                      ))}
                    </Select>
                  </label>
                  <label className="flex flex-col gap-1">
                    {t("proof.result")}
                    <Select className="field" value={result} onChange={(e) => setResult(e.target.value)}>
                      {(["passed", "warning", "failed"] as const).map((k) => (
                        <option key={k} value={k}>
                          {t(`proof.${k}`)}
                        </option>
                      ))}
                    </Select>
                  </label>
                </div>
                <label className="flex flex-col gap-1">
                  {t("proof.origin")}
                  <input
                    className="field"
                    required
                    maxLength={120}
                    value={source}
                    onChange={(e) => setSource(e.target.value)}
                  />
                </label>
                <span>{t("proof.identity")}</span>
                <label className="flex flex-col gap-1">
                  {t("proof.version")}
                  <input
                    className="field"
                    required
                    value={sourceVersion}
                    onChange={(e) => setVersion(e.target.value)}
                  />
                </label>
                <label className="flex flex-col gap-1">
                  {t("proof.commit")}
                  <input
                    className="field"
                    required={!!identity.commit}
                    value={commit}
                    onChange={(e) => setCommit(e.target.value)}
                  />
                </label>
                <label className="flex flex-col gap-1">
                  {t("proof.digest")}
                  <input
                    className="field"
                    required={!!identity.digest}
                    value={digest}
                    onChange={(e) => setDigest(e.target.value)}
                  />
                </label>
              </>
            )}
          </>
        )}
        {!api && (
          <label className="flex flex-col gap-1">
            {edit.mode === "waiver" ? t("proof.expires") : t("proof.time")}
            <input
              className="field"
              type="datetime-local"
              value={when}
              required
              onChange={(e) => setWhen(e.target.value)}
            />
          </label>
        )}
        <ErrorNote error={save.error} />
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={save.isPending || disabled}>
            {api ? t("proof.track") : title}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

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
  const [edit, setEdit] = useState<Edit>();
  const [last, setLast] = useState("");
  const qc = useQueryClient();
  const params = new URLSearchParams({ service, version, digest: digest ?? "", commit: commit ?? "" });
  const q = useQuery({
    queryKey: ["artifact-evidence", params.toString()],
    queryFn: () => call<View>("GET", url + "?" + params.toString()),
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
        {date(i.observed_at)} · {i.author && i.author + " · "}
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
        <Identity value={i} />
        {i.spec_hash && <code>SHA-256 · {i.spec_hash}</code>}
      </details>
      {i.exceptions?.map((ex) => (
        <p key={ex.id} className="m-0 text-muted">
          {(!ex.active || i.state !== "waived") && t("proof.expired") + " · "}
          {t("proof.exception", { who: ex.owner, until: date(ex.valid_until) })} · {ex.reason} · {ex.decided_by} ·{" "}
          {date(ex.decided_at)}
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
              <Identity value={d.key} />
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
                <Record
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

type Exposure = {
  environment: string;
  version: string;
  digest: string;
  reports: number;
  fresh: number;
  cves: string[];
  total: number;
};

function ServiceExposure({ identity }: { identity: EvidenceKey }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["artifact-exposure", identity.service],
    queryFn: () =>
      call<{ items: Exposure[] }>(
        "GET",
        "/devsecops/env-matrix/exposure?service=" + encodeURIComponent(identity.service),
      ),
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
