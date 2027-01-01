import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  artifactEvidenceApi,
  categories,
  phases,
  type Phase,
  type Category,
  type EvidenceKey,
  type EvidenceItem,
  type Outcome,
} from "../../api/artifactEvidenceApi";
import { useT } from "../../i18n/react";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { Dialog } from "../../components/work-ui";

export type EvidenceEdit = { mode: "external" | "api" } | { mode: "waiver"; item: EvidenceItem };

export function ArtifactIdentity({ value }: { value: Partial<EvidenceKey> }) {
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

export function ArtifactEvidenceForm({
  identity,
  edit,
  close,
  done,
}: {
  identity: EvidenceKey;
  edit: EvidenceEdit;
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
  const [result, setResult] = useState<Outcome>("passed");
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
        ? artifactEvidenceApi.waive({
            proof: edit.item.id,
            owner,
            reason,
            until: new Date(when).toISOString(),
          })
        : artifactEvidenceApi.add(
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
        <ArtifactIdentity value={identity} />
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
                    <Select className="field" value={result} onChange={(e) => setResult(e.target.value as Outcome)}>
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
