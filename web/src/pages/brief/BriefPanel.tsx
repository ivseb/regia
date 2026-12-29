import { AiMark } from "../../components/AiMark";
import { useDrivers } from "../../components/drivers";
import { GenerationProgress, useBriefGeneration, type Output } from "./BriefGeneration";
import { BriefScan } from "./BriefScan";
import { ProjectImport } from "../projects/ProjectImport";
import { Select } from "../../components/select";
import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type Application } from "../../api";
import { aiApi } from "../../api/aiApi";
import { eaApi } from "../../api/eaApi";
import { useT } from "../../i18n/react";
import type { BriefProps } from "./BriefEntry";
import {
  laws,
  liveApps,
  packet,
  NARRATIVE_FIELD,
  plainText,
  readBrief,
  readPacket,
  wordPictures,
  review,
  type Catalog,
  type DocumentText,
  type Draft,
  type Packet,
  type Requirement,
  type Suggestion,
} from "./brief";

type Props = BriefProps & { tenant: string; internal: boolean; generation: boolean; done: () => void };
type Preview = {
  fingerprint?: string;
  filename?: string;
  data: Packet;
  draft: Draft;
  visible: Map<string, Application>;
  partial: boolean;
  result?: Output;
  remote?: boolean;
  edited?: boolean;
};
type Failure = "invalid" | "invalidResult" | "error" | "failed" | "eaError";

function download(data: unknown, name: string) {
  const url = URL.createObjectURL(new Blob([JSON.stringify(data)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 2000);
}

async function loadCatalog() {
  const [apps, caps, graph] = await Promise.all([
    api.applications(),
    eaApi.capabilities().catch(() => null),
    eaApi.graph().catch(() => null),
  ]);
  return {
    catalog: { apps: apps.items, capabilities: caps?.items ?? [], edges: graph?.edges ?? [] },
    partial: !caps || !graph,
  };
}

export default function BriefPanel(props: Props) {
  const { tenant, internal, analysis } = props;
  const t = useT();
  const reasons = useDrivers().active.map((d) => d.key);
  const status = useQuery({
    queryKey: ["ai-status", tenant],
    queryFn: aiApi.status,
    staleTime: 0,
    refetchOnMount: "always",
    retry: false,
  });
  const [includePictures, setPictures] = useState(false);
  const [scan, setScan] = useState<{ file: File; word?: { doc: DocumentText; images: File[] } }>();
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<Preview>();
  const [consent, setConsent] = useState(false);
  const [failure, setFailure] = useState<Failure>();
  const [busy, setBusy] = useState(false);
  const doc = useRef<HTMLInputElement>(null),
    result = useRef<HTMLInputElement>(null);
  const data = preview?.data;
  const generation = useBriefGeneration();
  const configured = !status.isError && !status.isPending;
  const blocked = status.data?.budget?.state === "blocked";
  const available =
    props.generation &&
    configured &&
    status.data?.enabled &&
    status.data.features?.drafts &&
    (!data?.apps.length || status.data.features.impacts);
  const billing = status.data?.billing_paused?.drafts || (data?.apps.length && status.data?.billing_paused?.impacts);
  const online = available && !blocked && !billing && generation.error !== "billing";
  const canScan = configured && status.data?.ocr === true;
  const localFiles = configured && status.data?.local_brief === true;
  async function prepare(file?: File, local = false, extracted?: DocumentText, highlighted?: number[]) {
    if (busy || (local && !localFiles)) return;
    generation.reset();
    if (file && !local && !extracted && /\.(pdf|jpe?g|png)$/i.test(file.name)) {
      if (!canScan || !file.size || file.size > 16 * 1024 * 1024) return setFailure("invalid");
      setFailure(undefined);
      setScan({ file });
      return;
    }
    setBusy(true);
    setFailure(undefined);
    setConsent(false);
    let error: Failure = local ? "invalidResult" : "invalid";
    try {
      let catalog: Catalog | undefined,
        partial = false;
      if (internal) {
        error = "eaError";
        ({ catalog, partial } = await loadCatalog());
        error = local ? "invalidResult" : "invalid";
      }
      const visible = new Map((catalog ? liveApps(catalog) : []).map((a) => [a.key, a]));
      if (file && local) {
        if (file.size > 512000) throw Error();
        const value = JSON.parse(await file.text());
        const data = readPacket(value.packet, tenant, catalog);
        if (!value.answer) throw Error();
        setPreview({
          data,
          ...(props.project && preview && JSON.stringify(preview.data.sources) === JSON.stringify(data.sources)
            ? { fingerprint: preview.fingerprint, filename: preview.filename }
            : {}),
          visible,
          partial,
          edited: value.edited === true,
          draft: review(data, value.answer, reasons),
          result: { answer: value.answer, usage: value.usage },
        });
      } else {
        const parsed = extracted ?? (file ? await readBrief(file) : plainText(text));
        if (canScan && file && !extracted && parsed.media && (includePictures || !parsed.lines.length)) {
          const images = await wordPictures(file);
          setScan({ file, word: { doc: parsed, images } });
          return;
        }
        const data = packet(parsed, tenant, catalog, highlighted);
        let fingerprint: string | undefined;
        if (props.project && crypto.subtle) {
          const content = parsed.lines
            .map((l) => l.text)
            .join(" ")
            .normalize("NFC");
          fingerprint = Array.from(
            new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(content))),
          )
            .map((b) => b.toString(16).padStart(2, "0"))
            .join("");
        }
        setPreview({ data, visible, partial, draft: review(data), fingerprint, filename: file?.name });
      }
      setPictures(false);
      setText("");
      setScan(undefined);
    } catch {
      setFailure(error);
    } finally {
      setBusy(false);
    }
  }
  async function generate() {
    if (!online || !preview || !consent || busy) return;
    setBusy(true);
    setFailure(undefined);
    try {
      const result = await generation.start(preview.data, !!props.project);
      if (result) {
        const draft = review(preview.data, result.answer, reasons);
        setPreview({ ...preview, result, draft, remote: true });
      }
    } catch {
      setFailure("error");
    } finally {
      setBusy(false);
      setConsent(false);
      void status.refetch();
    }
  }
  const input = (local: boolean) => (
    <input
      type="file"
      hidden
      ref={local ? result : doc}
      accept={local ? ".json" : canScan ? ".docx,.txt,.md,.pdf,.png,.jpg,.jpeg" : ".docx,.txt,.md"}
      aria-label={local ? t("work.br.import") : t("work.br.read")}
      onChange={(e) => {
        const f = e.currentTarget.files?.[0];
        e.currentTarget.value = "";
        if (f) void prepare(f, local);
      }}
    />
  );
  const alternatives = (
    <div className="flex flex-col gap-2">
      {!props.project && !online && <p className="m-0 text-muted">{t("work.br.localNote")}</p>}
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn" disabled={busy} onClick={() => download(data, "brief.regia-input.json")}>
          {t("work.br.download")}
        </button>
        <button type="button" className="btn" disabled={busy} onClick={() => result.current?.click()}>
          {t("work.br.import")}
        </button>
      </div>
      <span className="text-[13px] text-muted">{t("work.br.sensitive")}</span>
    </div>
  );
  return (
    <div className="mt-4 flex min-w-0 flex-col gap-3 border-t border-hair pt-4">
      {input(false)}
      {localFiles && input(true)}
      {scan && canScan && (
        <BriefScan
          tenant={tenant}
          {...scan}
          busy={busy}
          onUse={(value, ids) => prepare(scan.file, false, value, ids)}
          onClose={() => {
            setScan(undefined);
            setFailure(undefined);
          }}
        />
      )}
      {!preview && !scan && (
        <>
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-primary" disabled={busy} onClick={() => doc.current?.click()}>
              {t("work.br.read")}
            </button>
            {localFiles && !online && (
              <button type="button" className="btn" disabled={busy} onClick={() => result.current?.click()}>
                {t("work.br.import")}
              </button>
            )}
          </div>
          <p className="m-0 text-muted">{t(canScan ? "work.br.scan.supported" : "work.br.supported")}</p>
          {canScan && (
            <label className="flex items-start gap-2">
              <input
                type="checkbox"
                className="mt-1"
                checked={includePictures}
                disabled={busy}
                onChange={(e) => setPictures(e.target.checked)}
              />
              {t("work.br.scan.include")}
            </label>
          )}
          {localFiles && online && (
            <details>
              <summary className="cursor-pointer font-semibold">{t("work.br.scan.alternative")}</summary>
              <button type="button" className="btn mt-2" disabled={busy} onClick={() => result.current?.click()}>
                {t("work.br.import")}
              </button>
            </details>
          )}
          <details>
            <summary className="cursor-pointer font-semibold">{t("work.br.paste")}</summary>
            <textarea
              disabled={busy}
              className="field my-2 min-h-32"
              aria-label={t("work.br.paste")}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
            <button type="button" disabled={busy || !text.trim()} onClick={() => prepare()} className="btn">
              {t("work.br.extract")}
            </button>
          </details>
        </>
      )}
      {busy && !generation.stage && <div role="status">{t("work.br.busy")}</div>}
      {failure && failure !== "failed" && (
        <div role="alert" className="text-flag">
          {t(`work.br.${failure}`)}
        </div>
      )}
      {data && preview && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <strong className="text-[16px]">{preview.result ? t("work.br.result") : t("work.br.preview")}</strong>
            <button
              type="button"
              className="btn"
              disabled={busy}
              onClick={() => {
                generation.reset();
                setPreview(undefined);
                setConsent(false);
                setFailure(undefined);
              }}
            >
              {t("work.br.reset")}
            </button>
          </div>
          {preview.partial && <div className="text-flag">{t("work.br.partial")}</div>}
          <div className="rounded-lg border border-hair bg-sel p-3">
            <strong>
              {t("work.br.counter", {
                n: data.sources.length,
                total: data.coverage.total,
                tables: data.coverage.tables,
              })}
            </strong>
            {!!(data.coverage.media + data.coverage.embedded + data.coverage.comments) && (
              <p className="mb-0 mt-1 text-muted">
                {t("work.br.omitted", {
                  media: data.coverage.media,
                  embedded: data.coverage.embedded,
                  comments: data.coverage.comments,
                })}
              </p>
            )}
            {laws(data.sources).length > 1 && (
              <p className="mb-0 mt-2 font-semibold text-flag">
                {t("work.br.warning", { refs: laws(data.sources).join(" · ") })}
              </p>
            )}
          </div>
          {!preview.result && (
            <>
              {generation.stage && <GenerationProgress stage={generation.stage} cancel={generation.cancel} />}
              {generation.error && (
                <p role="alert" className="m-0 font-semibold text-flag">
                  {t(`work.br.gen.${generation.error}`)}
                </p>
              )}
              {!!billing && !generation.error && (
                <p role="status" className="m-0 text-flag">
                  {t("work.br.gen.billing")}
                </p>
              )}
              {available && blocked && !generation.error && (
                <p role="status" className="m-0 text-flag">
                  {t("work.br.gen.budget")}
                </p>
              )}
              {online && !generation.stage && (
                <>
                  <label className="flex items-start gap-2">
                    <input
                      type="checkbox"
                      disabled={busy}
                      checked={consent}
                      onChange={(e) => setConsent(e.target.checked)}
                    />
                    {t("work.br.consent")}
                  </label>
                  <button
                    type="button"
                    disabled={!consent || busy}
                    className="btn btn-primary self-start"
                    onClick={generate}
                  >
                    <AiMark /> {t("work.br.send")}
                  </button>
                </>
              )}
              {localFiles &&
                !generation.stage &&
                (online ? (
                  <details>
                    <summary className="cursor-pointer text-muted">{t("work.br.scan.alternative")}</summary>
                    {alternatives}
                  </details>
                ) : (
                  alternatives
                ))}
            </>
          )}
          {props.project ? (
            <ProjectImport target={props.project.ref} {...preview} busy={busy} setBusy={setBusy} />
          ) : (
            <Review
              key={String(!!preview.result)}
              {...props}
              preview={preview}
              busy={busy}
              setBusy={setBusy}
              error={setFailure}
            />
          )}
          {localFiles && preview.remote && preview.result && (
            <div>
              <button
                type="button"
                className="btn"
                onClick={() => download({ packet: data, ...preview.result }, "brief.regia.json")}
              >
                {t("work.br.export")}
              </button>
              <p className="text-muted">
                {t("work.br.exportHint")} {t("work.br.sensitive")}
              </p>
            </div>
          )}
          {analysis && failure === "failed" && <div role="alert">{t("work.br.failed")}</div>}
        </>
      )}
    </div>
  );
}

type ReviewProps = Props & {
  preview: Preview;
  busy: boolean;
  setBusy: (busy: boolean) => void;
  error: (v?: Failure) => void;
};
function Review({ preview, analysis, portal, done, onApply, busy, setBusy, error, targets }: ReviewProps) {
  const t = useT();
  const drivers = useDrivers();
  const { draft, data, visible, result } = preview;
  const [edits, setEdits] = useState<Record<string, Requirement>>({});
  const reviewed = (key: "requirements" | "questions") => draft[key].map((r, i) => edits[key + i] ?? r);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [saved, setSaved] = useState<Set<string>>(new Set());
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [title, setTitle] = useState(draft.title);
  const [summary, setSummary] = useState(draft.summary);
  const [driver, setDriver] = useState(draft.driver);
  const sources = new Map(data.sources.map((s) => [s.id, s.text]));
  const target = (key: string) =>
    targets?.find(
      (f) => f.key === key && f.data_type === "text" && !f.multi && !f.archived && !f.locked && f.visible !== false,
    );
  const usage = result?.usage;
  const indirect = data.apps.filter((a) => !draft.impacts.some((h) => h.key === a.key));
  const select = (key: string, label: string, disabled = false) => (
    <label className="flex min-h-10 items-center gap-2 font-semibold">
      <input
        type="checkbox"
        className="size-4 shrink-0"
        disabled={disabled || busy}
        checked={picked.has(key) && !disabled}
        onChange={(e) => {
          const next = new Set(picked);
          if (e.target.checked) next.add(key);
          else next.delete(key);
          setPicked(next);
        }}
      />
      {label}
    </label>
  );
  const source = (id: number, expanded = false) => (
    <details key={String(expanded)} open={expanded} className="mt-1 text-[13px] text-muted">
      <summary className="cursor-pointer font-semibold">{t("work.br.source", { id })}</summary>
      <p className="my-1 border-l-2 border-rule pl-3">{sources.get(id)}</p>
    </details>
  );
  const note = (h: Suggestion) => notes[h.key] ?? h.why;
  const appLabel = (key: string) => [visible.get(key)?.code, visible.get(key)?.name].filter(Boolean).join(" · ");
  const selected = draft.impacts.filter(
    (h) => picked.has(h.key) && !saved.has(h.key) && !analysis?.existing.has(visible.get(h.key)!.id),
  );
  const kind = (h: Suggestion) => t(`work.br.${h.kind}`);
  const line = (h: Suggestion) =>
    [
      h.generated ? (preview.edited ? t("work.br.edited") : t("work.br.ai")) : t("work.br.rule"),
      kind(h),
      t("work.br.source", { id: h.ref }),
      note(h).trim(),
    ]
      .filter(Boolean)
      .join(" · ");
  const fieldLabel = (key: Draft["fields"][number]["key"]) => target(NARRATIVE_FIELD[key])?.name ?? t(`work.br.${key}`);
  const list = (key: "requirements" | "questions", rows: Requirement[]) =>
    rows.length > 0 && (
      <div>
        <h4 className="mb-1 mt-2 text-[16px]">{t(`work.br.${key}`)}</h4>
        {key === "requirements" && target("requisiti_business") && (
          <p className="my-1 text-muted">{t("work.br.to", { name: target("requisiti_business")!.name })}</p>
        )}
        {rows.map((r, i) => (
          <div className="border-t border-hair py-2" key={i}>
            {select(key + i, draft[key][i].text)}
            {picked.has(key + i) ? (
              <div className="ml-6 flex flex-col gap-2 rounded-lg bg-sel p-3">
                {source(r.ref, true)}
                {/\d/.test((sources.get(r.ref) ?? "") + r.text + r.test) && (
                  <strong className="text-[13px]">{t("work.br.checkValues")}</strong>
                )}
                <label>
                  {key === "requirements" ? t("work.br.editRequirement") : t("work.br.editQuestion")}
                  <textarea
                    disabled={busy}
                    className="field mt-1 min-h-20"
                    maxLength={500}
                    value={r.text}
                    onChange={(e) => setEdits({ ...edits, [key + i]: { ...r, text: e.target.value } })}
                  />
                </label>
                {key === "requirements" && (
                  <label>
                    {t("work.br.test")}
                    <textarea
                      disabled={busy}
                      className="field mt-1 min-h-20"
                      maxLength={500}
                      value={r.test}
                      onChange={(e) => setEdits({ ...edits, [key + i]: { ...r, test: e.target.value } })}
                    />
                  </label>
                )}
                {!r.text.trim() && <div role="alert">{t("work.br.emptyText")}</div>}
              </div>
            ) : (
              <>
                {r.test && (
                  <p className="my-1 pl-6">
                    {t("work.br.test")} · {r.test}
                  </p>
                )}
                <div className="pl-6">{source(r.ref)}</div>
              </>
            )}
          </div>
        ))}
      </div>
    );
  const describe = (key: "requirements" | "questions") =>
    reviewed(key).flatMap((r, i) =>
      picked.has(key + i)
        ? [
            `- ${r.text} (${t("work.br.source", { id: r.ref })})${r.test ? "\n  " + t("work.br.test") + " · " + r.test : ""}`,
          ]
        : [],
    );
  const incomplete = (["requirements", "questions"] as const).some((key) =>
    reviewed(key).some((r, i) => picked.has(key + i) && !r.text.trim()),
  );
  const section = (name: string, lines: string[]) => (lines.length ? [name, ...lines].join("\n") : "");
  const extra: Record<string, string> = {};
  const fallback: string[] = [];
  for (const field of draft.fields) {
    if (!picked.has(field.key)) continue;
    const value = (notes[field.key] ?? field.text).trim();
    if (!value) continue;
    const cited = value + " (" + t("work.br.source", { id: field.ref }) + ")";
    if (target(NARRATIVE_FIELD[field.key])) extra[NARRATIVE_FIELD[field.key]] = cited;
    else fallback.push(fieldLabel(field.key) + " · " + cited);
  }
  const requirements = describe("requirements");
  if (requirements.length && target("requisiti_business")) {
    extra.requisiti_business = requirements.map((r) => r.replaceAll("\n  ", " — ")).join("\n");
  }
  const description = [
    summary.trim(),
    ...data.sources.filter((s) => picked.has("p" + s.id)).map((s) => s.text),
    ...fallback,
    !extra.requisiti_business && section(t("work.br.requirements"), requirements),
    section(t("work.br.questions"), describe("questions")),
    section(
      t("work.br.note"),
      selected.map((h) => "- " + appLabel(h.key) + " · " + line(h)),
    ),
  ]
    .filter(Boolean)
    .join("\n\n");
  async function save() {
    if (!analysis || busy || !selected.length) return;
    setBusy(true);
    error();
    const recorded = new Set(saved);
    let failed = false;
    try {
      for (const h of selected) {
        try {
          await api.createImpact(analysis.request, {
            application_id: visible.get(h.key)!.id,
            change_kind: "pending",
            technical_note: line(h),
          });
          recorded.add(h.key);
        } catch {
          failed = true;
        }
      }
    } finally {
      setSaved(recorded);
      setBusy(false);
      analysis.refresh();
      if (failed) error("failed");
    }
  }
  return (
    <>
      {result && (
        <div className="flex flex-wrap gap-2 text-[13px] text-muted">
          <strong>
            {preview.edited ? t("work.br.edited") : preview.remote ? t("work.br.online") : t("work.br.local")}
          </strong>
          {usage && [usage.input, usage.output, usage.ms].every(Number.isFinite) && (
            <span>
              {t("work.br.usage", {
                input: usage.input,
                output: usage.output,
                seconds: (usage.ms / 1000).toFixed(1),
              })}
            </span>
          )}
          {preview.remote && typeof usage?.usd === "number" && (
            <span>{t("work.br.cost", { usd: usage.usd.toFixed(4) })}</span>
          )}
        </div>
      )}
      {result && (
        <div className="flex flex-wrap gap-2 text-[13px] font-semibold">
          {!analysis && (
            <span className="rounded-md bg-sel px-2 py-1">{t("work.br.countR", { n: draft.requirements.length })}</span>
          )}
          {!analysis && (
            <span className="rounded-md bg-sel px-2 py-1">{t("work.br.countQ", { n: draft.questions.length })}</span>
          )}
          {data.scope === "internal" && (
            <span className="rounded-md bg-sel px-2 py-1">{t("work.br.countI", { n: draft.impacts.length })}</span>
          )}
        </div>
      )}
      {draft.skipped > 0 && <div className="text-muted">{t("work.br.skipped", { n: draft.skipped })}</div>}
      <details>
        <summary className="cursor-pointer font-semibold">{t("work.br.view")}</summary>
        <div className="mt-2 max-h-80 overflow-y-auto rounded-lg border border-hair px-3">
          {data.sources.map((s) => (
            <div key={s.id} className="border-b border-hair py-2">
              <strong>{t("work.br.source", { id: s.id })}</strong>
              <p className="my-1">{s.text}</p>
              {!analysis && select("p" + s.id, t("work.br.pin"))}
            </div>
          ))}
          {data.apps.map((a) => (
            <p key={a.key}>
              <strong>
                {a.key} · {appLabel(a.key)}
              </strong>{" "}
              · {a.about}
            </p>
          ))}
        </div>
      </details>
      {!analysis && (
        <>
          <div className="grid min-w-0 gap-3 md:grid-cols-[2fr_1fr]">
            <label className="min-w-0 font-semibold">
              {t("work.br.title")}
              <input
                className="field mt-1"
                maxLength={500}
                disabled={busy}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            </label>
            <label className="min-w-0 font-semibold">
              {t("work.br.driver")}
              <Select className="field mt-1" value={driver} onChange={(e) => setDriver(e.target.value)}>
                <option value="">{t("work.br.unknown")}</option>
                {drivers.active.map(({ key: v, name: s }) => (
                  <option key={v} value={v}>
                    {s}
                  </option>
                ))}
              </Select>
            </label>
          </div>
          <label className="font-semibold">
            {t("work.br.summary")}
            <textarea
              className="field mt-1 min-h-24 font-normal"
              disabled={busy}
              value={summary}
              onChange={(e) => setSummary(e.target.value)}
            />
          </label>
          {draft.fields.length > 0 && (
            <div>
              <h4 className="mb-1 mt-2 text-[16px]">{t("work.br.context")}</h4>
              {draft.fields.map((f) => (
                <div key={f.key} className="border-t border-hair py-2">
                  {select(f.key, fieldLabel(f.key))}
                  <div className="pl-6">
                    {picked.has(f.key) ? (
                      <label>
                        {t("work.br.to", { name: target(NARRATIVE_FIELD[f.key])?.name ?? t("work.br.summary") })}
                        <textarea
                          className="field mt-1 min-h-20"
                          maxLength={500}
                          disabled={busy}
                          value={notes[f.key] ?? f.text}
                          onChange={(e) => setNotes({ ...notes, [f.key]: e.target.value })}
                        />
                      </label>
                    ) : (
                      <p className="my-1">{f.text}</p>
                    )}
                    {source(f.ref, picked.has(f.key))}
                  </div>
                </div>
              ))}
            </div>
          )}
          {list("requirements", reviewed("requirements"))}
          {list("questions", reviewed("questions"))}
        </>
      )}
      {data.scope === "internal" && (
        <div data-testid="brief-impacts">
          <h4 className="m-0 text-[16px]">{t("work.br.impacts", { count: draft.impacts.length })}</h4>
          <p className="mt-1 mb-2 text-muted">
            {!draft.impacts.length ? t("work.br.empty") : analysis ? t("work.br.review") : t("work.br.handoff")}
          </p>
          {draft.impacts.map((h) => {
            const app = visible.get(h.key)!;
            const exists = analysis?.existing.has(app.id) || saved.has(h.key);
            return (
              <div key={h.key} data-app-key={h.key} className="border-t border-hair py-2">
                <div className="flex flex-wrap items-center justify-between gap-x-3">
                  {select(h.key, appLabel(h.key), exists)}
                  <strong className={exists ? "text-muted" : "text-accent"}>
                    {saved.has(h.key) ? t("work.br.saved") : exists ? t("work.br.already") : kind(h)}
                  </strong>
                </div>
                <div className="pl-6">
                  <div className="text-[13px] text-muted">
                    {[
                      app.team,
                      h.generated ? (preview.edited ? t("work.br.edited") : t("work.br.ai")) : t("work.br.rule"),
                      h.basis === "exclusion"
                        ? t("work.br.exclusion")
                        : h.basis === "action"
                          ? t("work.br.action")
                          : t("work.br.match"),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </div>
                  {picked.has(h.key) && !exists ? (
                    <label className="mt-2 block">
                      {t("work.br.explain")}
                      <textarea
                        disabled={busy}
                        className="field"
                        maxLength={1000}
                        value={note(h)}
                        onChange={(e) => setNotes({ ...notes, [h.key]: e.target.value })}
                      />
                    </label>
                  ) : (
                    note(h) && <p className="my-1">{note(h)}</p>
                  )}
                  {source(h.ref, picked.has(h.key) && !exists)}
                </div>
              </div>
            );
          })}
          {!!indirect.length && (
            <details className="border-t border-hair py-2">
              <summary className="cursor-pointer font-semibold">
                {t("work.br.indirect", { count: indirect.length })}
              </summary>
              <p>{t("work.br.indirectText")}</p>
              {indirect.map((a) => (
                <div className="py-2" key={a.key}>
                  {appLabel(a.key)}{" "}
                  {a.match === "link" && a.via && visible.has(a.via) ? t("work.br.via", { key: a.via }) : ""}
                  {source(a.refs[0])}
                </div>
              ))}
            </details>
          )}
        </div>
      )}
      {analysis ? (
        draft.impacts.length > 0 && (
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={!selected.length || busy}
            onClick={save}
          >
            {t("work.br.save", { count: selected.length })}
          </button>
        )
      ) : (
        <>
          <p className="m-0 text-muted">
            {t("work.br.keep")} {portal ? t("work.br.portal") : ""}
          </p>
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={busy || incomplete || !(title.trim() || description)}
            onClick={() => {
              onApply?.({ title: title.trim(), description, driver }, extra);
              done();
            }}
          >
            {t("work.br.apply")}
          </button>
        </>
      )}
    </>
  );
}
