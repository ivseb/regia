import { useState, useRef } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type ProjectDoc, type Row, Excerpts, PriorDoc, kinds } from "./ProjectBriefHistory";
import { requirementsApi } from "../../api/requirementsApi";
import { projectsApi, projectKeys } from "../../api/projectsApi";
import { call } from "../../api";
import type { Draft, Packet } from "../brief/brief";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { plandocApi } from "../../api/docplanApi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { useT } from "../../i18n/react";

type Props = {
  draft: Draft;
  data: Packet;
  target?: string;
  fingerprint?: string;
  filename?: string;
  result?: unknown;
  busy: boolean;
  setBusy: (v: boolean) => void;
};
type Outcome = {
  status: "duplicate" | "restricted" | "ambiguous" | "new" | "review" | "simulated" | "saved";
  key?: string;
  title?: string;
  revision: number;
  can_update: boolean;
  match?: "origin" | "title" | "similar" | "exact" | "extract";
  previous?: ProjectDoc;
};

function suggestKind(s: string): ProjectDoc["kind"] {
  if (/\b(br|brd|business requirements?|requisiti di business)\b/i.test(s)) return "br";
  if (/\b(verbale|minutes|trascrizione)\b/i.test(s)) return "minutes";
  if (/\b(piano di test|test plan|test case)\b/i.test(s)) return "test";
  if (/\b(analisi|specifiche|analysis|specification)\b/i.test(s)) return "analysis";
  return "other";
}

function Delta({ before, after }: { before: ProjectDoc; after: ProjectDoc }) {
  const t = useT();
  const diff = (a: ProjectDoc, b: ProjectDoc) => a.sources.filter((x) => !b.sources.some((y) => x.text === y.text));
  const added = diff(after, before),
    missing = diff(before, after);
  return (
    <div className="mt-3 border-t border-rule pt-3">
      <strong>{t("work.br.p.diff")}</strong>
      <p>{t(added.length + missing.length ? "work.br.p.diffHelp" : "work.br.p.unchanged")}</p>
      {[added, missing].map((rows, i) => (
        <details key={i} className="mb-1">
          <summary className="cursor-pointer font-semibold">
            {t(i ? "work.br.p.missing" : "work.br.p.added", { n: rows.length })}
          </summary>
          {rows.map((x) => (
            <p key={x.id}>
              {t("work.br.source", { id: x.id })} · {x.text}
            </p>
          ))}
        </details>
      ))}
      <details>
        <summary className="cursor-pointer">{t("work.br.p.previous")}</summary>
        <PriorDoc doc={before} />
      </details>
    </div>
  );
}

type Metadata = {
  phase: string;
  source: "" | "demand" | "external";
  requestID: string;
  origin: string;
  kind?: ProjectDoc["kind"];
};

// Keep the user's choices when a generated draft replaces the textual preview.
// Recreate the proposal rows and always check duplicates again.
export function ProjectImport(props: Props) {
  const [meta, setMeta] = useState<Metadata>({ phase: "", source: "", requestID: "", origin: "" });
  return <ImportForm key={String(!!props.result)} {...props} meta={meta} setMeta={setMeta} />;
}

function ImportForm({
  data,
  draft,
  fingerprint,
  filename,
  target,
  result,
  busy,
  setBusy,
  meta,
  setMeta,
}: Props & {
  meta: Metadata;
  setMeta: (value: Metadata) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const demand = moduleOn(me.data, "demand");
  const phases = useQuery({
    queryKey: ["brief-phases", data.tenant, target || null],
    queryFn: async () => {
      if (target) return (await projectsApi.overview(target)).phases.map((p) => p.name);
      const [settings, templates] = await Promise.all([projectsApi.settings(), plandocApi.templates()]);
      const model = templates.items.find((m) => !m.archived && m.key === settings.default_template);
      return model?.phases.map((p) => p.name) ?? [];
    },
    retry: false,
  });
  const [out, setOut] = useState<Outcome>();
  const [confirmed, confirm] = useState(false);
  const [failure, fail] = useState<unknown>();
  const [trial, trialDone] = useState(false);
  const panel = useRef<HTMLDivElement>(null);
  const [doc, update] = useState<ProjectDoc>(() => {
    const base = filename
      ?.replace(/\.(?:docx|txt|md|pdf|png|jpe?g)$/i, "")
      .replace(/^(?:BRD?|Business Requirements?)\s*[-_–:]\s*/i, "")
      .replace(/_/g, " ");
    const excerpts = data.sources;
    const candidate = (re: RegExp, n: number) =>
      excerpts
        .filter((l) => l.text.length > 32 && re.test(l.text))
        .slice(0, n)
        .map((l) => ({ text: l.text, ref: l.id }));
    return {
      title: (draft.title || base || excerpts[0]?.text || "").slice(0, 200),
      summary: [
        draft.summary || excerpts.find((l) => l.text.length > 60)?.text || "",
        ...draft.fields.map((f) => f.text),
      ]
        .filter(Boolean)
        .join("\n\n"),
      phase: "",
      origin: "",
      kind: meta.kind ?? suggestKind([filename, ...excerpts.slice(0, 3).map((l) => l.text)].join(" ")),
      sources: excerpts,
      requirements: result
        ? draft.requirements
        : candidate(/\b(?:dovr\w*|deve|devono|must|shall|si richiede|occorre|è necessario)\b/i, 7),
      questions: result ? draft.questions : candidate(/\?|da (?:chiarire|confermare|verificare|definire)\b/i, 5),
      systems: draft.impacts.map((h) => {
        const app = data.apps.find((a) => a.key === h.key)!;
        return {
          application: h.key,
          ref: h.ref,
          text: [app.code, app.name, t(`work.br.${h.kind}`), h.why].filter(Boolean).join(" · "),
        };
      }),
    };
  });
  const reqSelected = doc.requirements.some((r) => r.create);
  const cfg = useQuery({
    queryKey: ["requirement-config", data.tenant],
    queryFn: requirementsApi.config,
    enabled: reqSelected,
    staleTime: 60000,
  });
  const needVerifier = (reqSelected && !doc.verifier) || doc.requirements.some((r) => r.create && !r.text.trim());
  const saved = out?.status === "saved";
  const review = out?.status === "review";
  const different = !!(review && target && target !== out?.key);
  const ready = out?.status === "new" || !!(review && out?.can_update && !different);
  const reset = () => {
    setOut(undefined);
    confirm(false);
    trialDone(false);
    fail(undefined);
  };
  const metadata = (patch: Partial<Metadata>) => {
    setMeta({ ...meta, ...patch });
    reset();
  };
  const change = (patch: Partial<ProjectDoc>) => {
    if (patch.kind) setMeta({ ...meta, kind: patch.kind });
    update({ ...doc, ...patch });
    trialDone(false);
    if ("title" in patch || "origin" in patch) reset();
  };
  const patchRow = (field: "requirements" | "systems", i: number, value: Partial<Row>) =>
    change({ [field]: doc[field].map((r, j) => (i === j ? { ...r, ...value } : r)) });
  const incomplete =
    (meta.source === "demand" && (!meta.requestID || !demand)) ||
    (meta.source === "external" && !meta.origin.trim()) ||
    (!!meta.phase && !phases.data?.includes(meta.phase));
  const unit = useOwnerUnit();
  // Un progetto nuovo dice di quale unità è; uno che c'è già la sua ce l'ha.
  const noUnit = unit.missing && !out?.key && !target;
  const execute = async (mode: "save" | "simulate" | "check") => {
    if (busy || incomplete) return;
    setBusy(true);
    fail(undefined);
    trialDone(false);
    try {
      const reply = await call<Outcome>("POST", "/projects/brief", {
        tenant: data.tenant,
        unit_id: unit.unitId,
        mode,
        document: { ...doc, phase: meta.phase, origin: meta.source === "external" ? meta.origin.trim() : "" },
        request_id: meta.source === "demand" ? meta.requestID : undefined,
        fingerprint,
        target: mode === "check" ? target : out?.key || target,
        revision: mode === "check" ? 0 : out?.revision || 0,
      });
      if (reply.status === "simulated") trialDone(true);
      else {
        if (reply.previous) {
          const previous = reply.previous;
          const existing = (row: Row, list: "requirements" | "systems") =>
            previous[list]?.some(
              (x) => x.key && (list === "systems" ? x.application === row.application : x.text === row.text),
            );
          update({
            ...doc,
            requirements: doc.requirements.map((r) => (existing(r, "requirements") ? { ...r, create: false } : r)),
            systems: doc.systems.map((r) => (existing(r, "systems") ? { ...r, create: false } : r)),
          });
        }
        setOut(reply);
        confirm(false);
      }
      if (reply.status === "saved") {
        void qc.invalidateQueries({ queryKey: projectKeys.list });
        void qc.invalidateQueries({ queryKey: ["brief-history"] });
        if (target) void qc.invalidateQueries({ predicate: (q) => q.queryKey.includes(target) });
      }
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
      requestAnimationFrame(() => panel.current?.scrollIntoView({ block: "nearest" }));
    }
  };

  const field = "field mt-1 w-full";
  const chooser = (list: "requirements" | "systems") =>
    doc[list].map((r, i) => {
      const wp = list === "systems";
      const known = out?.previous?.[list]?.some(
        (x) => x.key && (wp ? x.application === r.application : x.text === r.text),
      );
      const canCreate = !known && (!wp || draft.impacts[i].kind !== "none");
      return (
        <div key={i} className="border-t border-hair py-2">
          <label className="flex items-start gap-2">
            {canCreate && (
              <input
                type="checkbox"
                className="mt-1 size-4 shrink-0"
                checked={!!r.create}
                onChange={(e) => patchRow(list, i, { create: e.target.checked })}
              />
            )}
            <span>
              {canCreate && <strong>{t(wp ? "work.br.p.work" : "work.br.p.req")} · </strong>}
              {r.text}
              {known && <span className="block text-muted">{t("work.br.p.known")}</span>}
            </span>
          </label>
          {r.create && !wp && (
            <>
              <textarea
                className={field}
                aria-label={t("work.br.requirements")}
                value={r.text}
                onChange={(e) => patchRow(list, i, { text: e.target.value })}
              />
              <label>
                {t("work.br.test")}
                <textarea
                  className={field}
                  value={r.test || ""}
                  onChange={(e) => patchRow(list, i, { test: e.target.value })}
                />
              </label>
            </>
          )}
          <details open={r.create} className="mt-1 text-muted">
            <summary className="cursor-pointer text-accent">{t("work.br.source", { id: r.ref })}</summary>
            <p>{data.sources.find((x) => x.id === r.ref)?.text}</p>
          </details>
        </div>
      );
    });
  return (
    <div className="flex min-w-0 flex-col gap-3" data-testid="project-import">
      {!saved && (
        <>
          <p className="m-0 font-semibold">{t(result ? "work.br.p.reviewedP" : "work.br.p.localP")}</p>
          <fieldset className="m-0 grid min-w-0 gap-3 border-0 p-0 md:grid-cols-2" disabled={busy}>
            <label>
              {t("work.br.p.docKind")}
              <Select
                className={field}
                disabled={busy}
                value={doc.kind}
                onChange={(e) => change({ kind: e.target.value as ProjectDoc["kind"] })}
              >
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {t(`work.br.p.${k}`)}
                  </option>
                ))}
              </Select>
            </label>
            <label>
              {t("work.br.p.phase")}
              <Select
                className={field}
                aria-label={t("work.br.p.phase")}
                disabled={busy || !phases.data?.length}
                value={meta.phase}
                onChange={(e) => metadata({ phase: e.target.value })}
              >
                <option value="">{t(phases.isPending ? "work.br.p.loadingPhases" : "work.br.p.unknownPhase")}</option>
                {phases.data?.map((name) => (
                  <option value={name} key={name}>
                    {name}
                  </option>
                ))}
              </Select>
              <ErrorNote error={phases.error} />
            </label>
            <label className="md:col-span-2">
              {t("work.br.p.pTitle")}
              <input
                className={field}
                value={doc.title}
                maxLength={240}
                onChange={(e) => change({ title: e.target.value })}
              />
            </label>
            <label>
              {t("work.br.p.origin")}
              <Select
                className={field}
                aria-label={t("work.br.p.origin")}
                value={meta.source}
                disabled={busy}
                onChange={(e) => metadata({ source: e.target.value as Metadata["source"], requestID: "", origin: "" })}
              >
                <option value="">{t("work.br.p.noOrigin")}</option>
                {demand && <option value="demand">{t("work.br.p.inRegia")}</option>}
                <option value="external">{t("work.br.p.external")}</option>
              </Select>
            </label>
            {demand && meta.source === "demand" && (
              <label>
                {t("work.br.p.pickDemand")}
                <EntitySelect
                  kind="element"
                  types={["business_request"]}
                  memory="project-brief-demand"
                  className={field}
                  aria-label={t("work.br.p.pickDemand")}
                  disabled={busy}
                  placeholder={t("work.br.p.findDemand")}
                  value={meta.requestID}
                  onChange={(requestID) => metadata({ requestID })}
                />
              </label>
            )}
            {meta.source === "external" && (
              <label>
                {t("work.br.p.externalRef")}
                <input
                  className={field}
                  maxLength={140}
                  value={meta.origin}
                  onChange={(e) => metadata({ origin: e.target.value })}
                />
              </label>
            )}
            <p className="m-0 text-muted md:col-span-2">{t("work.br.p.t0")}</p>
            <label className="md:col-span-2">
              {t("work.br.p.summaryP")}
              <textarea
                className={field + " min-h-24"}
                value={doc.summary}
                onChange={(e) => change({ summary: e.target.value })}
              />
            </label>
          </fieldset>
          <Excerpts lines={doc.sources} />
          <p className="m-0 text-muted">{t("work.br.p.consentP")}</p>
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={!doc.title.trim() || busy || incomplete}
            onClick={() => execute("check")}
          >
            {t(out ? "work.br.p.again" : "work.br.p.check")}
          </button>
        </>
      )}
      <div ref={panel} aria-live="polite">
        {out && (
          <div className="rounded-lg border border-rule bg-sel p-4" data-testid="project-match">
            <strong className="block text-[17px]">{t(`work.br.p.${out.status}`)}</strong>
            {out.key && (
              <Link
                className="my-2 block font-semibold text-accent underline"
                to="/e/$key"
                params={{ key: out.key }}
                search={{ tab: "documents" }}
              >
                {t("work.br.p.openP")} · {out.key} · {out.title}
              </Link>
            )}
            {out.status === "new" && <p>{t("work.br.p.newHelp")}</p>}
            {out.status === "duplicate" && (
              <p>{t(out.match === "extract" ? "work.br.p.sameExtract" : "work.br.p.same")}</p>
            )}
            {review && (
              <>
                {out.match && (
                  <p>
                    {t(
                      out.match === "origin"
                        ? "work.br.p.originMatch"
                        : out.match === "title"
                          ? "work.br.p.titleMatch"
                          : "work.br.p.near",
                    )}
                  </p>
                )}
                <p>
                  {t(different ? "work.br.p.different" : !out.can_update ? "work.br.p.noEdit" : "work.br.p.preserve")}
                </p>
                {out.previous && <Delta before={out.previous} after={doc} />}
              </>
            )}
            {saved && <p>{t("work.br.p.version", { n: out.revision })}</p>}
          </div>
        )}
      </div>
      {(!out || ready) && (
        <fieldset disabled={busy} className="m-0 min-w-0 border-0 p-0">
          <legend className="font-bold">{t("work.br.p.rows")}</legend>
          <p className="text-muted">{t("work.br.p.rowsHint")}</p>
          {(["requirements", "systems"] as const).map(
            (f) =>
              !!doc[f].length && (
                <details key={f} className="my-2 rounded-lg border border-hair p-3">
                  <summary className="cursor-pointer font-semibold">
                    {f === "systems"
                      ? t("work.br.impacts", { count: doc.systems.length })
                      : t("work.br.requirements") + " · " + doc.requirements.length}
                  </summary>
                  {chooser(f)}
                </details>
              ),
          )}
          {reqSelected && (
            <div className="mb-3">
              <strong>{t("work.br.p.verifier")}</strong>
              <Select
                aria-label={t("work.br.p.verifier")}
                className={field}
                value={doc.verifier || ""}
                onChange={(e) => change({ verifier: e.target.value })}
              >
                <option value="">{t("work.br.p.select")}</option>
                <optgroup label={t("work.br.p.teams")}>
                  {cfg.data?.teams
                    .filter((x) => !x.archived)
                    .map((x) => (
                      <option key={x.key} value={"team:" + x.key}>
                        {x.name}
                      </option>
                    ))}
                </optgroup>
                <optgroup label={t("work.br.p.roles")}>
                  {cfg.data?.roles.map((x) => (
                    <option key={x.key} value={"role:" + x.key}>
                      {x.name}
                    </option>
                  ))}
                </optgroup>
              </Select>
              <ErrorNote error={cfg.error} />
            </div>
          )}
          {!!doc.questions.length && (
            <details className="my-2 rounded-lg border border-hair p-3">
              <summary className="cursor-pointer font-semibold">
                {t("work.br.questions")} · {doc.questions.length}
              </summary>
              {doc.questions.map((q, i) => (
                <p key={i}>
                  {q.text} · {t("work.br.source", { id: q.ref })}
                </p>
              ))}
            </details>
          )}
        </fieldset>
      )}
      {ready && (
        <>
          {!out?.key && !target && <OwnerUnitField unit={unit} className="mb-2 max-w-[640px]" />}
          {review && (
            <label className="flex items-center gap-2 font-semibold">
              <input type="checkbox" checked={confirmed} disabled={busy} onChange={(e) => confirm(e.target.checked)} />
              {t("work.br.p.confirm")}
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              className="btn"
              type="button"
              disabled={busy || incomplete || needVerifier || noUnit || (review && !confirmed)}
              onClick={() => execute("simulate")}
            >
              {t("work.br.p.simulate")}
            </button>
            <button
              className="btn btn-primary"
              type="button"
              disabled={busy || incomplete || needVerifier || noUnit || (review && !confirmed)}
              onClick={() => execute("save")}
            >
              {t(review ? "work.br.p.revision" : "work.br.p.createP")}
            </button>
          </div>
          {trial && (
            <p role="status" className="font-semibold">
              {t("work.br.p.simulated")}
            </p>
          )}
        </>
      )}
      <ErrorNote error={failure} />
    </div>
  );
}
