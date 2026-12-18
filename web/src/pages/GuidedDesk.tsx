import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useMe } from "../shell";
import { useT } from "../i18n/react";
import { ApiError, call, type Member } from "../api";
import { reportApi } from "../reportApi";
import { aiApi } from "../aiApi";
import { AiMark } from "../AiMark";
import { moduleOn } from "../modules";
import { ErrorNote } from "../ui";
import type { GuideIndex } from "./GuidedEntry";
import "./guided.css";

const standard = ["idea", "people", "goal", "boundary", "scope", "example", "constraint"] as const;
const detailed = [...standard, "exception", "acceptance", "handover"] as const;
type Field = (typeof detailed)[number] | "title" | "summary";
type Point = Field | "ready";
type Note = { title: string; summary: string; question: string; why: string; check: string };
type Draft = {
  id: string;
  owner: string;
  revision: number;
  stage: "demand" | "idea";
  request?: string;
  published?: string;
  portal?: string;
  entry?: string;
  answers: Partial<Record<Field, string>>;
  people: { id: string; name: string }[];
  recent: {
    revision: number;
    author: string;
    at: string;
    field: Field | "invite" | "revoke" | "publish" | "portal";
    text: string;
  }[];
  advice: {
    scenario?: "channels" | "transfer" | "continuity";
    focus: "tax" | "commission" | "payment" | "claims" | "digital" | "data" | "general";
    clash: boolean;
    multi?: boolean;
    next: Point;
    size?: "small" | "medium" | "large";
    matches?: { app: string; code: string; key: string; capability: string; recorded: boolean; via?: string }[];
  };
};
type Edit = {
  field: Field | "invite" | "revoke" | "publish" | "delete";
  text?: string;
  title?: string;
  entry?: string;
};
type T = ReturnType<typeof useT>;
const fields = (d: Draft) => (d.stage === "idea" ? standard : detailed);
function question(t: T, d: Draft, k: Point) {
  if (k === "scope" && d.advice.scenario === "channels") return t("guidaidea.channelScope");
  if (k === "example" && d.advice.scenario === "transfer") return t("guidaidea.correction");
  if (k === "acceptance" && d.advice.scenario === "continuity") return t("guidaidea.continuity");
  if (k === "boundary" && d.advice.focus === "digital" && d.advice.clash) return t("guidaidea.where");
  if (k === "boundary") return t(`guidaidea.boundary.${d.advice.focus}`);
  return t(`guidaidea.q.${k}`);
}
function report(t: T, d: Draft) {
  const intro = d.answers.summary || d.answers.idea;
  return [
    d.request,
    intro,
    ...fields(d)
      .filter((k) => k !== "idea" && d.answers[k])
      .map((k) => t(`guidaidea.label.${k}`) + "\n" + d.answers[k]),
  ]
    .filter(Boolean)
    .join("\n\n");
}
function titleOf(d: Draft) {
  return (
    d.answers.title ||
    d.answers.idea
      ?.split(/[\n.!?]/)[0]
      ?.trim()
      .slice(0, 120) ||
    ""
  );
}

export default function GuidedDesk({
  index,
  source,
  portalEntry,
  close,
}: {
  index: GuideIndex;
  portalEntry?: string;
  source?: string;
  close: () => void;
}) {
  const t = useT(),
    qc = useQueryClient();
  const root = useRef<HTMLDialogElement>(null);
  const me = useMe().data;
  const active = me?.active_tenant;
  const tenant = active?.tenant_id;
  const [id, pick] = useState("");
  const [idea, setIdea] = useState("");
  const [request, setRequest] = useState(source || "");
  const [changed, dirty] = useState(false);
  const leave = (back = false) => {
    if ((changed || idea.trim()) && !window.confirm(t("guidaidea.dirty"))) return;
    dirty(false);
    setIdea("");
    setRequest("");
    start.reset();
    if (back) pick("");
    else close();
  };
  useEffect(() => {
    const dialog = root.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  useEffect(() => {
    if (!changed && !idea.trim()) return;
    const guard = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", guard);
    return () => window.removeEventListener("beforeunload", guard);
  }, [changed, idea]);
  const key = (value: string) => ["guided-draft", tenant, active?.member_id, value];
  const draft = useQuery({
    queryKey: key(id),
    enabled: !!id,
    queryFn: () => call<Draft>("GET", "/demand/guides/" + id),
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: true,
    refetchInterval: 30000,
  });
  const start = useMutation({
    mutationFn: (existing: boolean) =>
      call<Draft>("POST", "/demand/guides", { tenant, ...(existing ? { request: request.trim() } : { text: idea }) }),
    onSuccess: (d) => {
      qc.setQueryData(key(d.id), d);
      pick(d.id);
      setIdea("");
      setRequest("");
      void qc.invalidateQueries({ queryKey: ["guided"] });
    },
  });
  const selected = draft.data;
  const projects = moduleOn(me, "projects");
  const choices = index.items.filter((row) => row.stage !== "demand" || projects);
  const [view, setView] = useState(!!source);
  const [opening, openSource] = useState(!!source);
  return (
    <dialog
      ref={root}
      className="guided-desk"
      data-testid="guided-desk"
      aria-label={t("guidaidea.name")}
      onCancel={(e) => {
        e.preventDefault();
        leave();
      }}
    >
      <header className="gd-bar">
        <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
          {id ? (
            <button
              type="button"
              className="gd-link"
              onClick={() => {
                leave(true);
                openSource(false);
                setView(false);
              }}
            >
              ← {t("guidaidea.back")}
            </button>
          ) : (
            <strong>{t("guidaidea.name")}</strong>
          )}
          {selected && id && !draft.isError && (
            <span className={changed ? "text-warn" : "text-ok"} role="status">
              {changed ? t("guidaidea.pending") : "✓ " + t("guidaidea.saved", { n: selected.revision })}
            </span>
          )}
        </div>
        <button className="btn btn-quiet" type="button" onClick={() => leave()}>
          {t("guidaidea.close")} <span aria-hidden="true">×</span>
        </button>
      </header>
      {!id ? (
        <div className="gd-grid gd-start">
          <section className="gd-write">
            <span className="gd-tag">{t(view ? "guidaidea.demand" : "guidaidea.begin")}</span>
            <h2>{t(view ? "guidaidea.startDemand" : "guidaidea.greeting")}</h2>
            {!view ? (
              <>
                <p className="text-muted">{t("guidaidea.lead")}</p>
                <textarea
                  className="field gd-paper"
                  autoFocus
                  maxLength={8000}
                  aria-label={t("guidaidea.greeting")}
                  placeholder={t("guidaidea.placeholder")}
                  value={idea}
                  onChange={(e) => setIdea(e.target.value)}
                />
                <div className="gd-row">
                  <button
                    className="btn btn-primary"
                    type="button"
                    disabled={!idea.trim() || start.isPending}
                    onClick={() => start.mutate(false)}
                  >
                    {t("guidaidea.create")} →
                  </button>
                  {!idea.trim() && (
                    <button className="gd-link" type="button" onClick={() => setIdea(t("guidaidea.demoText"))}>
                      {t("guidaidea.demo")}
                    </button>
                  )}
                </div>
              </>
            ) : (
              <>
                <label>
                  {t("guidaidea.ref")}
                  <input
                    className="field mt-1 w-full"
                    maxLength={60}
                    value={request}
                    onChange={(e) => setRequest(e.target.value)}
                  />
                </label>
                <button
                  className="btn btn-primary self-start"
                  type="button"
                  disabled={!request.trim() || start.isPending}
                  onClick={() => start.mutate(true)}
                >
                  {t("guidaidea.demandGo")} →
                </button>
              </>
            )}
            {view && start.error ? (
              <p role="alert" className="text-flag">
                {t("guidaidea.invalid")}
              </p>
            ) : (
              <ErrorNote error={start.error} />
            )}
            <p className="text-[13px] text-muted">{t("guidaidea.safe")}</p>
            {projects && (
              <button
                type="button"
                className="gd-link self-start"
                onClick={() => {
                  setView(!view);
                  openSource(false);
                  start.reset();
                }}
              >
                {t(view ? "guidaidea.begin" : "guidaidea.after")}
              </button>
            )}
          </section>
          <aside className="gd-read">
            <h3>{t("guidaidea.pick")}</h3>
            {!choices.length && <p className="text-muted">{t("guidaidea.none")}</p>}
            {choices
              .filter((x) => !opening || !source || x.stage === "demand")
              .map((x) => (
                <button
                  key={x.id}
                  data-guide-id={x.id}
                  className="gd-resume"
                  type="button"
                  onClick={() => {
                    if (idea.trim() && !window.confirm(t("guidaidea.dirty"))) return;
                    setIdea("");
                    pick(x.id);
                  }}
                >
                  <span>
                    {t(x.published ? "guidaidea.sent" : x.stage === "idea" ? "guidaidea.request" : "guidaidea.demand")}{" "}
                    · {new Date(x.at).toLocaleDateString()}
                  </span>
                  <strong>{x.title}</strong>
                  <span>{x.owner} →</span>
                </button>
              ))}
          </aside>
        </div>
      ) : draft.isError ? (
        <div className="p-6">
          <ErrorNote error={draft.error} />
        </div>
      ) : !selected ? (
        <p role="status" className="p-6">
          {t("guidaidea.wait")}
        </p>
      ) : (
        <Editor
          key={id}
          portalEntry={portalEntry}
          d={selected}
          dirty={dirty}
          close={close}
          refresh={async () => {
            await draft.refetch();
          }}
          update={(data) => {
            qc.setQueryData(key(id), data);
            if (!data) pick("");
            for (const query of ["guided", "portal", "search"]) void qc.invalidateQueries({ queryKey: [query] });
          }}
        />
      )}
    </dialog>
  );
}

type Editing = { field: Point; text: string; revision: number };
function Editor({
  portalEntry,
  d,
  dirty,
  close,
  refresh,
  update,
}: {
  portalEntry?: string;
  d: Draft;
  dirty: (x: boolean) => void;
  close: () => void;
  refresh: () => Promise<void>;
  update: (d?: Draft) => void;
}) {
  const t = useT();
  const account = useMe().data;
  const me = account?.active_tenant;
  const tenant = me?.tenant_id;
  const company = account?.tenants.find((o) => o.tenant_id === tenant)?.name ?? "Regia";
  const owner = d.owner === me?.member_id || me?.permissions.includes("*");
  const internal = me?.permissions.some((p) => ["*", "element.read"].includes(p));
  const portal =
    (portalEntry !== undefined || !me?.permissions.some((p) => ["*", "element.write"].includes(p))) &&
    d.owner === me?.member_id;
  const entries = useQuery({ queryKey: ["portal"], queryFn: reportApi.portal, enabled: portal });
  const choices = entries.data?.entries.filter((x) => x.type === "business_request") ?? [];
  const [choice, choose] = useState(portalEntry ?? "");
  const entry = choices.find((x) => x.key === choice)?.key ?? (choices.length === 1 ? choices[0].key : "");
  const [edit, setEdit] = useState<Editing>();
  const [proposal, setProposal] = useState<{ revision: number; note: Note }>();
  const [consent, agree] = useState(false);
  const [review, showReview] = useState<{ title: string; text: string; revision: number }>();
  const [copy, setCopy] = useState(false);
  const [failed, copyFailed] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const field = edit?.field ?? d.advice.next;
  const current = field !== "ready" ? (d.answers[field] ?? "") : "";
  const answer = edit?.text ?? current;
  const unsaved = !!review || answer !== current;
  const seq = fields(d);
  const count = seq.filter((k) => !!d.answers[k]).length;
  const status = useQuery({ queryKey: ["ai-status", tenant], queryFn: aiApi.status, staleTime: 0, retry: false });
  const online = status.data?.enabled && status.data.features?.bozze && !status.isError;
  const blocked = status.data?.budget?.state === "blocked";
  const url = "/demand/guides/" + d.id;
  const save = useMutation({
    mutationFn: (e: Edit) =>
      call<Draft>(e.field === "delete" ? "DELETE" : "PATCH", url, {
        ...e,
        tenant,
        revision: review?.revision ?? edit?.revision ?? d.revision,
      }),
    onSuccess: (result, e) => {
      if (!["invite", "revoke"].includes(e.field)) {
        setEdit(undefined);
        showReview(undefined);
        dirty(false);
      }
      setCopy(false);
      setProposal(undefined);
      agree(false);
      update(result);
    },
  });
  const suggest = useMutation({
    mutationFn: async () => ({
      revision: d.revision,
      note: await call<Note>(
        "POST",
        url + "/suggest",
        { tenant, revision: d.revision, consent: true },
        undefined,
        AbortSignal.timeout(62000),
      ),
    }),
    onSuccess: (result) => {
      setProposal(result);
      agree(false);
    },
    onError: (error) => {
      agree(false);
      if (error instanceof ApiError && error.code === "ai.provider_billing") void status.refetch();
    },
  });
  const billing =
    status.data?.billing_paused?.bozze ||
    (suggest.error instanceof ApiError && suggest.error.code === "ai.provider_billing");
  const busy = save.isPending || suggest.isPending;
  const stale = !!((edit && edit.revision !== d.revision) || (review && review.revision !== d.revision));
  const conflict = save.error instanceof ApiError && save.error.status === 409;
  const proposed = proposal?.revision === d.revision ? proposal.note : undefined;
  useEffect(() => {
    dirty(unsaved);
  }, [unsaved, dirty]);
  const select = (k: Point, value?: string) => {
    if (busy || (unsaved && !window.confirm(t("guidaidea.dirty")))) return;
    setEdit({ field: k, text: value ?? (k === "ready" ? "" : (d.answers[k] ?? "")), revision: d.revision });
    showReview(undefined);
    save.reset();
    requestAnimationFrame(() => {
      box.current?.focus();
      box.current?.scrollIntoView({ block: "nearest" });
    });
  };
  const done = field === "ready";
  const left = seq.filter((k) => k !== field && !d.answers[k]);
  const title = titleOf(d) || t("guidaidea.fallback"),
    body = report(t, d);
  const compare = async () => {
    await refresh();
    save.reset();
  };
  const official = !!(d.published || d.portal);
  const original = d.answers.summary ? (["summary", ...seq.slice(1)] as Field[]) : [...seq];
  const finalText = official
    ? d.recent.find((row) => row.field === "publish" || row.field === "portal")?.text
    : undefined;
  const textOut = title + "\n\n" + (finalText || body);
  const typed = (k: Field) => (!official && edit?.field === k && edit.text.trim() ? edit.text : d.answers[k]);
  const download = useMutation({
    mutationFn: async (kind: "pdf" | "docx") => {
      const root = document.createElement("article");
      const add = (tag: "h1" | "h2" | "p", text: string) => {
        const block = document.createElement(tag);
        block.textContent = text;
        root.append(block);
      };
      add("h1", title);
      if (d.request) add("p", d.request);
      if (finalText) {
        finalText.split("\n").forEach((line) => add("p", line));
      } else {
        for (const k of original) {
          add("h2", t(`guidaidea.label.${k}`));
          (d.answers[k] || t("guidaidea.note")).split("\n").forEach((line) => add("p", line));
        }
      }
      const { downloadFile } = await import("../documentFile");
      await downloadFile(root, kind, {
        title,
        company,
        stamp: t("guidaidea.format", { n: d.revision }),
        source: new URL(internal ? "/richieste" : "/portale", location.origin).href,
      });
    },
  });
  return (
    <div className="gd-grid">
      <section className="gd-write">
        <div className="gd-row">
          <span className="gd-tag">
            {t(d.stage === "demand" ? "guidaidea.demand" : "guidaidea.request")}
            {d.request && " · " + d.request}
          </span>
          <span className="text-[13px] text-muted">{t("guidaidea.number", { n: count, total: seq.length })}</span>
        </div>
        <div className="gd-ticks" aria-hidden="true">
          {seq.map((k) => (
            <span key={k} className={d.answers[k] ? "gd-done" : field === k ? "gd-now" : ""} />
          ))}
        </div>
        {official ? (
          <>
            <h2>{t(d.portal ? "guidaidea.label.portal" : "guidaidea.sent")}</h2>
            <p>{t(d.portal ? "guidaidea.portalNext" : "guidaidea.finished")}</p>
            {d.portal && d.entry && d.portal !== "-" && (
              <Link
                className="btn btn-primary self-start"
                to="/portale/nuova"
                search={{ tipo: d.entry, bozza: d.portal }}
                onClick={close}
              >
                {t("guidaidea.portalLink")} →
              </Link>
            )}
            {d.published && d.published !== "-" && (
              <Link
                className="btn btn-primary self-start"
                to={internal ? "/e/$key" : "/portale/richieste/$key"}
                params={{ key: d.published }}
                onClick={close}
              >
                {t("guidaidea.openRequest", { key: d.published })} →
              </Link>
            )}
          </>
        ) : review ? (
          <>
            <h2>{t(portal ? "guidaidea.portalReview" : "guidaidea.publish")}</h2>
            <p>{t(portal ? "guidaidea.portalHelp" : "guidaidea.publishHelp")}</p>
            {portal && (
              <>
                <ErrorNote error={entries.error} />
                {choices.length > 1 && (
                  <fieldset className="flex min-w-0 flex-col gap-1">
                    <legend>{t("guidaidea.portalChoose")}</legend>
                    {choices.map((x) => (
                      <label key={x.key} className="flex min-h-11 items-center gap-2">
                        <input
                          type="radio"
                          name="guide-portal"
                          disabled={busy}
                          checked={entry === x.key}
                          onChange={() => choose(x.key)}
                        />
                        {x.label}
                      </label>
                    ))}
                  </fieldset>
                )}
                {entries.isSuccess && !choices.length && <p role="alert">{t("guidaidea.portalClosed")}</p>}
              </>
            )}
            {!portal && status.data?.submit_analysis && (
              <p className="text-[13px] text-muted">
                <AiMark /> {t("guidaidea.warnWork")}
              </p>
            )}
            <input
              className="field"
              aria-label={t("guidaidea.label.title")}
              value={review.title}
              maxLength={180}
              onChange={(e) => showReview({ ...review, title: e.target.value })}
            />
            <textarea
              className="field min-h-56"
              maxLength={18000}
              aria-label={t("guidaidea.preview")}
              value={review.text}
              onChange={(e) => showReview({ ...review, text: e.target.value })}
            />
            <div className="gd-row">
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy || stale || (portal && !entry) || !review.title.trim() || !review.text.trim()}
                onClick={() =>
                  save.mutate({
                    field: "publish",
                    entry: portal ? entry : undefined,
                    title: review.title,
                    text: review.text,
                  })
                }
              >
                {t(portal ? "guidaidea.portalTransfer" : "guidaidea.confirm")}
              </button>
              <button type="button" className="btn" disabled={busy} onClick={() => showReview(undefined)}>
                {t("guidaidea.cancel")}
              </button>
            </div>
          </>
        ) : (
          <>
            {field === "boundary" && d.advice.clash && <div className="gd-conflict">{t("guidaidea.clash")}</div>}
            <h2 data-testid="guide-question">{question(t, d, field)}</h2>
            {done ? (
              <>
                <p>{t("guidaidea.ready")}</p>
                {d.stage === "idea" &&
                  (owner ? (
                    <button
                      type="button"
                      className="btn btn-primary self-start"
                      disabled={busy}
                      onClick={() => showReview({ title, text: body, revision: d.revision })}
                    >
                      {t(portal ? "guidaidea.portalReview" : "guidaidea.publish")} →
                    </button>
                  ) : (
                    <p>{t("guidaidea.ownerOnly")}</p>
                  ))}
              </>
            ) : (
              <>
                {field === "boundary" && d.advice.focus === "tax" && (
                  <>
                    <div className="gd-row">
                      {(["guidaidea.first", "guidaidea.second"] as const).map((key) => (
                        <button
                          type="button"
                          key={key}
                          className="btn"
                          disabled={busy || stale || conflict}
                          aria-pressed={answer === t(key)}
                          onClick={() => setEdit({ field, text: t(key), revision: d.revision })}
                        >
                          {t(key)}
                        </button>
                      ))}
                    </div>
                    <p className="text-[13px] text-muted">{t("guidaidea.alternative")}</p>
                  </>
                )}
                {d.advice.multi &&
                  ["scope", "example", "boundary"].includes(field) &&
                  !(field === "scope" && d.advice.scenario === "channels") &&
                  !(field === "example" && d.advice.scenario === "transfer") && (
                    <p className="text-muted">{t("guidaidea.cross")}</p>
                  )}
                <textarea
                  key={field}
                  ref={box}
                  aria-label={t(`guidaidea.label.${field}`)}
                  data-testid="guide-answer"
                  disabled={busy}
                  className="field gd-answer"
                  maxLength={field === "idea" ? 8000 : field === "summary" ? 4000 : field === "title" ? 180 : 1800}
                  placeholder={t("guidaidea.answer")}
                  value={answer}
                  onChange={(e) => setEdit({ field, text: e.target.value, revision: edit?.revision ?? d.revision })}
                />
                <div className="gd-row">
                  <button
                    type="button"
                    className="btn btn-primary"
                    data-testid="guide-save"
                    disabled={busy || !answer.trim() || stale || conflict}
                    onClick={() => save.mutate({ field, text: answer })}
                  >
                    {t(save.isPending ? "guidaidea.saving" : "guidaidea.submit")} →
                  </button>
                  {edit && field !== d.advice.next ? (
                    <button className="gd-link" type="button" disabled={busy} onClick={() => select(d.advice.next)}>
                      {t("guidaidea.later")}
                    </button>
                  ) : (
                    left.length > 0 && (
                      <button type="button" className="gd-link" disabled={busy} onClick={() => select(left[0])}>
                        {t("guidaidea.skip")}
                      </button>
                    )
                  )}
                </div>
                <p className="text-[13px] text-muted">{t("guidaidea.hint")}</p>
              </>
            )}
            {billing && (
              <div className="gd-box" role="status" data-testid="guide-billing">
                <AiMark /> {t("guidaidea.billing")}
              </div>
            )}
            {online && !billing && (
              <details className="gd-box" data-testid="guide-ai">
                <summary>
                  <AiMark busy={suggest.isPending} /> {t("guidaidea.ai")}
                </summary>
                {blocked ? (
                  <p>{t("guidaidea.requestBlocked")}</p>
                ) : suggest.isPending ? (
                  <p role="status">{t("guidaidea.thinking")}</p>
                ) : (
                  <>
                    <label className="mt-2 flex items-start gap-2 text-[13px]">
                      <input
                        type="checkbox"
                        className="mt-1 shrink-0"
                        checked={consent}
                        disabled={unsaved}
                        onChange={(e) => agree(e.target.checked)}
                      />
                      {t("guidaidea.consent")}
                    </label>
                    <button
                      type="button"
                      className="btn mt-2"
                      disabled={!consent || busy || unsaved}
                      onClick={() => suggest.mutate()}
                    >
                      {t("guidaidea.send")}
                    </button>
                  </>
                )}
                {suggest.error && (
                  <p role="alert" className="text-flag">
                    {t("guidaidea.aiFail")}
                  </p>
                )}
                {proposal && !proposed && <p>{t("guidaidea.stale")}</p>}
                {proposed && (
                  <div className="gd-proposal">
                    <span className="gd-tag">{t("guidaidea.proposal")}</span>
                    <strong>{proposed.question}</strong>
                    <span>{proposed.why}</span>
                    <b>{proposed.title}</b>
                    <span>{proposed.summary}</span>
                    <button
                      className="gd-link self-start"
                      type="button"
                      disabled={busy || unsaved}
                      onClick={() => select("title", proposed.title)}
                    >
                      {t("guidaidea.edit", { section: t("guidaidea.label.title") })}
                    </button>
                    <button
                      className="btn self-start"
                      type="button"
                      disabled={busy || unsaved}
                      onClick={() => select("summary", proposed.summary)}
                    >
                      {t("guidaidea.apply")}
                    </button>
                    <strong>{t("guidaidea.check")}</strong>
                    <span>{proposed.check}</span>
                  </div>
                )}
              </details>
            )}
          </>
        )}
        {stale || conflict ? (
          <div role="alert" className="gd-conflict">
            {t("guidaidea.conflict")}
            {stale ? (
              <>
                <p>
                  {t("guidaidea.now")} · {current || body}
                </p>
                <button
                  className="btn"
                  type="button"
                  onClick={() => {
                    if (edit) setEdit({ ...edit, revision: d.revision });
                    if (review) showReview(undefined);
                    save.reset();
                  }}
                >
                  {t("guidaidea.revise")}
                </button>
              </>
            ) : (
              <button className="btn" type="button" onClick={() => void compare()}>
                {t("guidaidea.reload")}
              </button>
            )}
          </div>
        ) : (
          <ErrorNote error={save.error} />
        )}
        <button
          type="button"
          className="gd-link gd-phone"
          onClick={() => document.getElementById("guided-preview")?.scrollIntoView()}
        >
          {t("guidaidea.preview")} ↓
        </button>
        <People d={d} owner={!!owner} busy={busy || unsaved} save={save.mutate} />
        <details className="gd-box">
          <summary>{t("guidaidea.timeline")}</summary>
          {d.recent.map((h) => (
            <div key={h.revision} className="border-t border-hair py-2 text-[13px]">
              <strong>{h.author}</strong> · {t(`guidaidea.label.${h.field}`)} · {new Date(h.at).toLocaleString()}
              <p className="whitespace-pre-wrap">{h.text}</p>
            </div>
          ))}
        </details>
        {owner && (
          <button
            type="button"
            className="gd-link self-start text-[13px]"
            disabled={busy}
            onClick={() => {
              if (window.confirm(t("guidaidea.confirmDelete"))) save.mutate({ field: "delete" });
            }}
          >
            {t("guidaidea.delete")}
          </button>
        )}
      </section>
      <aside id="guided-preview" className="gd-read" data-testid="guide-preview">
        <div className="gd-row">
          <span className="gd-tag">{t("guidaidea.preview")}</span>
          <span className="text-[12px] text-muted">
            {d.people.length === 1 ? t("guidaidea.mine") : t("guidaidea.shared", { n: d.people.length })}
          </span>
        </div>
        {!official && <p className="text-[13px] text-muted">{t("guidaidea.titleHelp")}</p>}
        <article className="gd-document">
          <button type="button" className="gd-heading" disabled={busy || official} onClick={() => select("title")}>
            {typed("title") || title || t("guidaidea.untitled")}
          </button>
          {finalText ? (
            <p className="whitespace-pre-wrap">{finalText}</p>
          ) : (
            original.map((k) => (
              <button
                type="button"
                className="gd-paragraph"
                data-active={k === field}
                data-empty={!typed(k)}
                key={k}
                disabled={busy || official}
                aria-label={t("guidaidea.edit", { section: t(`guidaidea.label.${k}`) })}
                onClick={() => select(k)}
              >
                <b>{t(`guidaidea.label.${k}`)}</b>
                <span className={typed(k) ? "whitespace-pre-wrap" : "text-muted italic"}>
                  {typed(k) || t("guidaidea.note")}
                </span>
              </button>
            ))
          )}
        </article>
        {d.answers.summary && !official && (
          <p className="text-[13px] text-muted">
            {t("guidaidea.limits")} {t("guidaidea.watch")}
          </p>
        )}
        <div className="gd-row">
          <button
            type="button"
            className="btn"
            disabled={unsaved}
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(textOut);
                setCopy(true);
                copyFailed(false);
              } catch {
                copyFailed(true);
              }
            }}
          >
            {t(copy ? "guidaidea.copied" : "guidaidea.copy")}
          </button>
          {(["docx", "pdf"] as const).map((kind) => (
            <button
              type="button"
              className="btn"
              key={kind}
              data-testid={"guide-" + kind}
              disabled={download.isPending || unsaved}
              onClick={() => download.mutate(kind)}
            >
              {t(kind === "pdf" ? "knowledge.file.pdf" : "knowledge.file.docx")}
            </button>
          ))}
        </div>
        {failed && <p role="status">{t("guidaidea.failedCopy")}</p>}
        <ErrorNote error={download.error} />
        {d.advice.matches?.length ? (
          <details className="gd-box" data-testid="guide-impact">
            <summary>{t("guidaidea.tech")}</summary>
            <p>{t("guidaidea.reason")}</p>
            {d.advice.matches.map((m) => (
              <div key={m.key} className="my-2 border-t border-hair pt-2">
                <b>
                  {m.app} · {m.code}
                </b>
                <br />
                {m.capability && m.capability + " · "}
                {m.via
                  ? t("guidaidea.via", { code: m.via })
                  : t(m.recorded ? "guidaidea.known" : "guidaidea.candidate")}
              </div>
            ))}
            <strong>{t("guidaidea.workflow")}</strong>
            <p>
              {t(
                d.advice.scenario === "transfer"
                  ? "guidaidea.align"
                  : d.advice.scenario === "continuity"
                    ? "guidaidea.confirmScope"
                    : d.advice.multi
                      ? "guidaidea.involve"
                      : "guidaidea.single",
              )}
            </p>
            <strong>{t("guidaidea.estimate")}</strong>
            {d.advice.size ? (
              <>
                <p className="font-bold">
                  {t("guidaidea.rate", { range: { small: "5–20", medium: "20–60", large: "60–150" }[d.advice.size] })}
                </p>
                <p>{t("guidaidea.basis", { n: d.advice.matches.length })}</p>
              </>
            ) : (
              <p>{t("guidaidea.hold")}</p>
            )}
          </details>
        ) : null}
      </aside>
    </div>
  );
}

function People({ d, owner, busy, save }: { d: Draft; owner: boolean; busy: boolean; save: (e: Edit) => void }) {
  const t = useT();
  const [typed, write] = useState("");
  const [q, set] = useState("");
  useEffect(() => {
    const id = setTimeout(() => set(typed.trim()), 300);
    return () => clearTimeout(id);
  }, [typed]);
  const people = useQuery({
    queryKey: ["guided-people", d.id, q],
    queryFn: () => call<{ items: Member[] }>("GET", "/members?q=" + encodeURIComponent(q)),
    enabled: owner && q.length >= 2,
    retry: false,
    gcTime: 0,
  });
  const options = people.data?.items
    .filter(
      (m) => !m.service && !d.people.some((p) => p.id === m.id) && ["standard", "requester"].includes(m.member_type),
    )
    .slice(0, 8);
  return (
    <details className="gd-box" data-testid="guide-people">
      <summary>
        {t("guidaidea.who")} · {d.people.length}
      </summary>
      <p>{t("guidaidea.collaboration")}</p>
      {d.people.map((p) => (
        <div key={p.id} className="gd-row my-2">
          <strong>{p.name}</strong>
          {owner && p.id !== d.owner && (
            <button
              type="button"
              className="gd-link"
              disabled={busy}
              onClick={() => save({ field: "revoke", text: p.id })}
            >
              {t("guidaidea.remove", { name: p.name })}
            </button>
          )}
        </div>
      ))}
      {owner && !d.published && !d.portal && (
        <>
          <p>{t("guidaidea.peopleHelp")}</p>
          <input
            className="field mt-2 w-full"
            aria-label={t("guidaidea.person")}
            placeholder={t("guidaidea.person")}
            value={typed}
            onChange={(e) => write(e.target.value)}
          />
          {typed.trim() === q &&
            options?.map((p) => (
              <button
                className="gd-link block"
                type="button"
                key={p.id}
                disabled={busy}
                onClick={() => {
                  save({ field: "invite", text: p.id });
                  write("");
                }}
              >
                {t("guidaidea.add", { name: p.display_name })}
              </button>
            ))}
          {q && options?.length === 0 && <p>{t("guidaidea.noPeople")}</p>}
          <ErrorNote error={people.error} />
        </>
      )}
    </details>
  );
}
