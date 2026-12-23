import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { ApiError, call } from "../../api";
import { reportApi } from "../../api/reportApi";
import { aiApi, aiPatience } from "../../api/aiApi";
import { AiMark } from "../../components/AiMark";
import { moduleOn } from "../../modules";
import { ErrorNote } from "../../components/ui";
import type { GuideIndex } from "./GuidedEntry";
import {
  fieldsOf,
  formRows,
  question,
  report,
  titleOf,
  type Draft,
  type Edit,
  type Field,
  type Note,
  type Point,
  type TalkFile,
} from "./guidedModel";
import { GuidedPeople } from "./GuidedPeople";
import { Talk } from "./Talk";
import { TalkStart } from "./TalkStart";
import { SimilarBox } from "../portal/SimilarBox";
import "./guided.css";

/** Il racconto si offre solo se la funzione è accesa e si può usare davvero. */
function useAssistant(tenant?: string) {
  const status = useQuery({ queryKey: ["ai-status", tenant], queryFn: aiApi.status, staleTime: 0, retry: false });
  const online = !!status.data?.enabled && !!status.data.features?.drafts && !status.isError;
  const blocked = status.data?.budget?.state === "blocked";
  const paused = !!status.data?.billing_paused?.drafts;
  return { status, online, blocked, paused, talks: online && !blocked && !paused, local: !!status.data?.local };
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
    if ((changed || idea.trim()) && !window.confirm(t("ideaGuide.dirty"))) return;
    dirty(false);
    setIdea("");
    setRequest("");
    setFirst(undefined);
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
  const assistant = useAssistant(tenant);
  const [first, setFirst] = useState<{ file?: TalkFile }>();
  const [alone, writeAlone] = useState(false);
  const start = useMutation({
    mutationFn: ({ existing, file }: { existing?: boolean; file?: TalkFile }) =>
      call<Draft>("POST", "/demand/guides", {
        tenant,
        ...(existing
          ? { request: request.trim() }
          : { text: idea.trim() || t("ideaGuide.talk.fromFile", { name: file?.name ?? "" }) }),
      }),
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
  const talking = !view && !alone && assistant.talks;
  return (
    <dialog
      ref={root}
      className="guided-desk"
      data-testid="guided-desk"
      aria-label={t("ideaGuide.name")}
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
              ← {t("ideaGuide.back")}
            </button>
          ) : (
            <strong>{t("ideaGuide.name")}</strong>
          )}
          {selected && id && !draft.isError && (
            <span className={changed ? "text-warn" : "text-ok"} role="status">
              {changed ? t("ideaGuide.pending") : "✓ " + t("ideaGuide.saved", { n: selected.revision })}
            </span>
          )}
        </div>
        <button className="btn btn-quiet" type="button" onClick={() => leave()}>
          {t("ideaGuide.close")} <span aria-hidden="true">×</span>
        </button>
      </header>
      {!id ? (
        <div className="gd-grid gd-start">
          <section className="gd-write">
            <span className="gd-tag">{t(view ? "ideaGuide.demand" : "ideaGuide.begin")}</span>
            {!talking && <h2>{t(view ? "ideaGuide.startDemand" : "ideaGuide.greeting")}</h2>}
            {talking ? (
              <TalkStart
                local={assistant.local}
                idea={idea}
                setIdea={setIdea}
                busy={start.isPending}
                error={start.error}
                manual={() => writeAlone(true)}
                start={(file) => {
                  setFirst({ file });
                  start.mutate({ file });
                }}
              />
            ) : !view ? (
              <>
                <p className="text-muted">{t("ideaGuide.lead")}</p>
                <textarea
                  className="field gd-paper"
                  autoFocus
                  maxLength={8000}
                  aria-label={t("ideaGuide.greeting")}
                  placeholder={t("ideaGuide.placeholder")}
                  value={idea}
                  onChange={(e) => setIdea(e.target.value)}
                />
                <div className="gd-row">
                  <button
                    className="btn btn-primary"
                    type="button"
                    disabled={!idea.trim() || start.isPending}
                    onClick={() => start.mutate({})}
                  >
                    {t("ideaGuide.create")} →
                  </button>
                  {!idea.trim() && (
                    <button className="gd-link" type="button" onClick={() => setIdea(t("ideaGuide.demoText"))}>
                      {t("ideaGuide.demo")}
                    </button>
                  )}
                </div>
              </>
            ) : (
              <>
                <label>
                  {t("ideaGuide.ref")}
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
                  onClick={() => start.mutate({ existing: true })}
                >
                  {t("ideaGuide.demandGo")} →
                </button>
              </>
            )}
            {view && start.error ? (
              <p role="alert" className="text-flag">
                {t("ideaGuide.invalid")}
              </p>
            ) : (
              !talking && <ErrorNote error={start.error} />
            )}
            {!talking && <p className="text-[13px] text-muted">{t("ideaGuide.safe")}</p>}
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
                {t(view ? "ideaGuide.begin" : "ideaGuide.after")}
              </button>
            )}
          </section>
          <aside className="gd-read">
            <h3>{t("ideaGuide.pick")}</h3>
            {!choices.length && <p className="text-muted">{t("ideaGuide.none")}</p>}
            {choices
              .filter((x) => !opening || !source || x.stage === "demand")
              .map((x) => (
                <button
                  key={x.id}
                  data-guide-id={x.id}
                  className="gd-resume"
                  type="button"
                  onClick={() => {
                    if (idea.trim() && !window.confirm(t("ideaGuide.dirty"))) return;
                    setIdea("");
                    setFirst(undefined);
                    pick(x.id);
                  }}
                >
                  <span>
                    {t(x.published ? "ideaGuide.sent" : x.stage === "idea" ? "ideaGuide.request" : "ideaGuide.demand")}{" "}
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
          {t("ideaGuide.wait")}
        </p>
      ) : (
        <Editor
          key={id}
          portalEntry={portalEntry}
          d={selected}
          dirty={dirty}
          close={close}
          first={first}
          refresh={async () => (await draft.refetch()).data}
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
  first,
  refresh,
  update,
}: {
  portalEntry?: string;
  d: Draft;
  dirty: (x: boolean) => void;
  close: () => void;
  first?: { file?: TalkFile };
  refresh: () => Promise<Draft | undefined>;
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
  const seq = fieldsOf(d);
  const count = seq.filter((k) => !!d.answers[k]).length;
  const assistant = useAssistant(tenant);
  const { status, online, blocked } = assistant;
  const navigate = useNavigate();
  const [alone, writeAlone] = useState(!first && !d.turns.length);
  const [typing, setTyping] = useState(false);
  const [waiting, setWaiting] = useState(false);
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
      // Dal racconto si passa dritti al modulo: ciò che manca lo mostra il modulo stesso.
      if (e.field === "publish" && d.turns.length && result?.portal && result.entry) {
        close();
        void navigate({ to: "/portal/new", search: { kind: result.entry, draft: result.portal } });
      }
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
        AbortSignal.timeout(aiPatience),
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
    assistant.paused || (suggest.error instanceof ApiError && suggest.error.code === "ai.provider_billing");
  const busy = save.isPending || suggest.isPending || waiting;
  const stale = !!((edit && edit.revision !== d.revision) || (review && review.revision !== d.revision));
  const conflict = save.error instanceof ApiError && save.error.status === 409;
  const proposed = proposal?.revision === d.revision ? proposal.note : undefined;
  useEffect(() => {
    dirty(unsaved || typing);
  }, [unsaved, typing, dirty]);
  const select = (k: Point, value?: string) => {
    if (busy || (unsaved && !window.confirm(t("ideaGuide.dirty")))) return;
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
  const title = titleOf(d) || t("ideaGuide.fallback"),
    body = report(t, d);
  const compare = async () => {
    await refresh();
    save.reset();
  };
  const original = d.answers.summary ? (["summary", ...seq.slice(1)] as Field[]) : [...seq];
  const official = !!(d.published || d.portal);
  const talkable = assistant.talks && d.stage === "idea" && !official;
  const talking = talkable && !alone;
  // Nel racconto accanto si legge solo ciò che c'è già, più il punto di cui si sta parlando.
  const about = d.turns.at(-1)?.about;
  const answers = d.answers as Record<string, string | undefined>;
  const lines = talking ? original.filter((k) => answers[k] || k === about || k === edit?.field) : original;
  const lit = talking ? (edit?.field ?? about) : field;
  const chosen = choices.find((x) => x.key === (entry || d.entry));
  const finish = () => {
    setEdit(undefined);
    // Con un solo modulo possibile non c'è nulla da scegliere: si va dove si controlla e si invia.
    if (portal && entry) save.mutate({ field: "publish", entry, title, text: body });
    else showReview({ title, text: body, revision: d.revision });
  };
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
          add("h2", t(`ideaGuide.label.${k}`));
          (d.answers[k] || t("ideaGuide.note")).split("\n").forEach((line) => add("p", line));
        }
      }
      const { downloadFile } = await import("../../lib/documentFile");
      await downloadFile(root, kind, {
        title,
        company,
        stamp: t("ideaGuide.format", { n: d.revision }),
        source: new URL(internal ? "/requests" : "/portal", location.origin).href,
      });
    },
  });
  return (
    <div className="gd-grid">
      <section className="gd-write">
        <div className="gd-row">
          <span className="gd-tag">
            {t(d.stage === "demand" ? "ideaGuide.demand" : "ideaGuide.request")}
            {d.request && " · " + d.request}
          </span>
          {!talking && (
            <span className="text-[13px] text-muted">{t("ideaGuide.number", { n: count, total: seq.length })}</span>
          )}
        </div>
        {!talking && (
          <div className="gd-ticks" aria-hidden="true">
            {seq.map((k) => (
              <span key={k} className={d.answers[k] ? "gd-done" : field === k ? "gd-now" : ""} />
            ))}
          </div>
        )}
        {talking && (
          <div hidden={!!edit || !!review}>
            <Talk
              d={d}
              tenant={tenant}
              me={me?.member_id}
              entry={portal ? entry : ""}
              local={assistant.local}
              first={first}
              ready={!portal || !entries.isPending}
              busy={busy}
              setBusy={setWaiting}
              typing={setTyping}
              refresh={refresh}
              update={update}
              manual={() => writeAlone(true)}
              finish={owner ? finish : undefined}
            />
          </div>
        )}
        {official ? (
          <>
            <h2>{t(d.portal ? "ideaGuide.label.portal" : "ideaGuide.sent")}</h2>
            <p>{t(d.portal ? "ideaGuide.portalNext" : "ideaGuide.finished")}</p>
            {d.portal && d.entry && d.portal !== "-" && (
              <Link
                className="btn btn-primary self-start"
                to="/portal/new"
                search={{ kind: d.entry, draft: d.portal }}
                onClick={close}
              >
                {t("ideaGuide.portalLink")} →
              </Link>
            )}
            {d.published && d.published !== "-" && (
              <Link
                className="btn btn-primary self-start"
                to={internal ? "/e/$key" : "/portal/requests/$key"}
                params={{ key: d.published }}
                onClick={close}
              >
                {t("ideaGuide.openRequest", { key: d.published })} →
              </Link>
            )}
          </>
        ) : review ? (
          <>
            <h2>{t(portal ? "ideaGuide.portalReview" : "ideaGuide.publish")}</h2>
            <p>{t(portal ? "ideaGuide.portalHelp" : "ideaGuide.publishHelp")}</p>
            {portal && (
              <>
                <ErrorNote error={entries.error} />
                {choices.length > 1 && (
                  <fieldset className="flex min-w-0 flex-col gap-1">
                    <legend>{t("ideaGuide.portalChoose")}</legend>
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
                {entries.isSuccess && !choices.length && <p role="alert">{t("ideaGuide.portalClosed")}</p>}
              </>
            )}
            {!portal && status.data?.submit_analysis && (
              <p className="text-[13px] text-muted">
                <AiMark /> {t("ideaGuide.warnWork")}
              </p>
            )}
            <input
              className="field"
              aria-label={t("ideaGuide.label.title")}
              value={review.title}
              maxLength={180}
              onChange={(e) => showReview({ ...review, title: e.target.value })}
            />
            <textarea
              className="field min-h-56"
              maxLength={18000}
              aria-label={t("ideaGuide.preview")}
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
                {t(portal ? "ideaGuide.portalTransfer" : "ideaGuide.confirm")}
              </button>
              <button type="button" className="btn" disabled={busy} onClick={() => showReview(undefined)}>
                {t("ideaGuide.cancel")}
              </button>
            </div>
          </>
        ) : talking && !edit ? null : (
          <>
            {field === "boundary" && d.advice.clash && <div className="gd-conflict">{t("ideaGuide.clash")}</div>}
            <h2 data-testid="guide-question">{question(t, d, field)}</h2>
            {done ? (
              <>
                <p>{t("ideaGuide.ready")}</p>
                {d.stage === "idea" &&
                  (owner ? (
                    <button
                      type="button"
                      className="btn btn-primary self-start"
                      disabled={busy}
                      onClick={() => showReview({ title, text: body, revision: d.revision })}
                    >
                      {t(portal ? "ideaGuide.portalReview" : "ideaGuide.publish")} →
                    </button>
                  ) : (
                    <p>{t("ideaGuide.ownerOnly")}</p>
                  ))}
              </>
            ) : (
              <>
                {field === "boundary" && d.advice.focus === "tax" && (
                  <>
                    <div className="gd-row">
                      {(["ideaGuide.first", "ideaGuide.second"] as const).map((key) => (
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
                    <p className="text-[13px] text-muted">{t("ideaGuide.alternative")}</p>
                  </>
                )}
                {d.advice.multi &&
                  ["scope", "example", "boundary"].includes(field) &&
                  !(field === "scope" && d.advice.scenario === "channels") &&
                  !(field === "example" && d.advice.scenario === "transfer") && (
                    <p className="text-muted">{t("ideaGuide.cross")}</p>
                  )}
                <textarea
                  key={field}
                  ref={box}
                  aria-label={t(`ideaGuide.label.${field}`)}
                  data-testid="guide-answer"
                  disabled={busy}
                  className="field gd-answer"
                  maxLength={field === "idea" ? 8000 : field === "summary" ? 4000 : field === "title" ? 180 : 1800}
                  placeholder={t("ideaGuide.answer")}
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
                    {t(save.isPending ? "ideaGuide.saving" : "ideaGuide.submit")} →
                  </button>
                  {talking ? (
                    <>
                      {current && field !== "title" && field !== "idea" && (
                        <button
                          className="gd-link"
                          type="button"
                          disabled={busy || stale || conflict}
                          onClick={() => save.mutate({ field, text: "" })}
                        >
                          {t("ideaGuide.talk.remove")}
                        </button>
                      )}
                      <button className="gd-link" type="button" disabled={busy} onClick={() => setEdit(undefined)}>
                        {t("ideaGuide.cancel")}
                      </button>
                    </>
                  ) : edit && field !== d.advice.next ? (
                    <button className="gd-link" type="button" disabled={busy} onClick={() => select(d.advice.next)}>
                      {t("ideaGuide.later")}
                    </button>
                  ) : (
                    left.length > 0 && (
                      <button type="button" className="gd-link" disabled={busy} onClick={() => select(left[0])}>
                        {t("ideaGuide.skip")}
                      </button>
                    )
                  )}
                </div>
                {!talking && <p className="text-[13px] text-muted">{t("ideaGuide.hint")}</p>}
              </>
            )}
            {billing && (
              <div className="gd-box" role="status" data-testid="guide-billing">
                <AiMark /> {t("ideaGuide.billing")}
              </div>
            )}
            {d.stage === "idea" && online && !billing && blocked && <p>{t("ideaGuide.requestBlocked")}</p>}
            {talkable && alone && (
              <div className="gd-box" data-testid="talk-help">
                <p>
                  <AiMark /> {t("ideaGuide.talk.helpText")}
                </p>
                <button type="button" className="btn mt-2" disabled={busy || unsaved} onClick={() => writeAlone(false)}>
                  {t("ideaGuide.talk.help")}
                </button>
              </div>
            )}
            {d.stage === "demand" && online && !billing && (
              <details className="gd-box" data-testid="guide-ai">
                <summary>
                  <AiMark busy={suggest.isPending} /> {t("ideaGuide.ai")}
                </summary>
                {blocked ? (
                  <p>{t("ideaGuide.requestBlocked")}</p>
                ) : suggest.isPending ? (
                  <p role="status">{t("ideaGuide.thinking")}</p>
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
                      {t("ideaGuide.consent")}
                    </label>
                    <button
                      type="button"
                      className="btn mt-2"
                      disabled={!consent || busy || unsaved}
                      onClick={() => suggest.mutate()}
                    >
                      {t("ideaGuide.send")}
                    </button>
                  </>
                )}
                {suggest.error && (
                  <p role="alert" className="text-flag">
                    {t("ideaGuide.aiFail")}
                  </p>
                )}
                {proposal && !proposed && <p>{t("ideaGuide.stale")}</p>}
                {proposed && (
                  <div className="gd-proposal">
                    <span className="gd-tag">{t("ideaGuide.proposal")}</span>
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
                      {t("ideaGuide.edit", { section: t("ideaGuide.label.title") })}
                    </button>
                    <button
                      className="btn self-start"
                      type="button"
                      disabled={busy || unsaved}
                      onClick={() => select("summary", proposed.summary)}
                    >
                      {t("ideaGuide.apply")}
                    </button>
                    <strong>{t("ideaGuide.check")}</strong>
                    <span>{proposed.check}</span>
                  </div>
                )}
              </details>
            )}
          </>
        )}
        {stale || conflict ? (
          <div role="alert" className="gd-conflict">
            {t("ideaGuide.conflict")}
            {stale ? (
              <>
                <p>
                  {t("ideaGuide.now")} · {current || body}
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
                  {t("ideaGuide.revise")}
                </button>
              </>
            ) : (
              <button className="btn" type="button" onClick={() => void compare()}>
                {t("ideaGuide.reload")}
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
          {t("ideaGuide.preview")} ↓
        </button>
        {talkable && !review && d.answers.title && (
          <SimilarBox text={d.answers.title} onLeave={close} inside={!portal} />
        )}
        <GuidedPeople d={d} owner={!!owner} busy={busy || unsaved} save={save.mutate} />
        <details className="gd-box">
          <summary>{t("ideaGuide.timeline")}</summary>
          {d.recent.map((h) => (
            <div key={h.revision} className="border-t border-hair py-2 text-[13px]">
              <strong>{h.author}</strong> · {t(`ideaGuide.label.${h.field}`)} · {new Date(h.at).toLocaleString()}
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
              if (window.confirm(t("ideaGuide.confirmDelete"))) save.mutate({ field: "delete" });
            }}
          >
            {t("ideaGuide.delete")}
          </button>
        )}
      </section>
      <aside id="guided-preview" className="gd-read" data-testid="guide-preview">
        <div className="gd-row">
          <span className="gd-tag">{t(talking ? "ideaGuide.talk.sheet" : "ideaGuide.preview")}</span>
          <span className="text-[12px] text-muted">
            {d.people.length === 1 ? t("ideaGuide.mine") : t("ideaGuide.shared", { n: d.people.length })}
          </span>
        </div>
        {!official && (!talking || !!d.turns.length) && (
          <p className="text-[13px] text-muted">{t("ideaGuide.titleHelp")}</p>
        )}
        <article className="gd-document">
          <button type="button" className="gd-heading" disabled={busy || official} onClick={() => select("title")}>
            {typed("title") || title || t("ideaGuide.untitled")}
          </button>
          {finalText ? (
            <p className="whitespace-pre-wrap">{finalText}</p>
          ) : (
            lines.map((k) => (
              <button
                type="button"
                className="gd-paragraph"
                data-active={k === lit}
                data-empty={!typed(k)}
                key={k}
                disabled={busy || official}
                aria-label={t("ideaGuide.edit", { section: t(`ideaGuide.label.${k}`) })}
                onClick={() => select(k)}
              >
                <b>{t(`ideaGuide.label.${k}`)}</b>
                <span className={typed(k) ? "whitespace-pre-wrap" : "text-muted italic"}>
                  {typed(k) || t(talking ? "ideaGuide.talk.soon" : "ideaGuide.note")}
                </span>
              </button>
            ))
          )}
          {!finalText &&
            formRows(d, chosen).map((row) => (
              <div className="gd-paragraph" key={row.key}>
                <b>{row.label}</b>
                <span>{row.value}</span>
              </div>
            ))}
        </article>
        {!finalText && formRows(d, chosen).length > 0 && (
          <p className="text-[13px] text-muted">{t("ideaGuide.talk.form")}</p>
        )}
        {d.answers.summary && !official && !talking && (
          <p className="text-[13px] text-muted">
            {t("ideaGuide.limits")} {t("ideaGuide.watch")}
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
            {t(copy ? "ideaGuide.copied" : "ideaGuide.copy")}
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
        {failed && <p role="status">{t("ideaGuide.failedCopy")}</p>}
        <ErrorNote error={download.error} />
        {d.advice.matches?.length ? (
          <details className="gd-box" data-testid="guide-impact">
            <summary>{t("ideaGuide.tech")}</summary>
            <p>{t("ideaGuide.reason")}</p>
            {d.advice.matches.map((m) => (
              <div key={m.key} className="my-2 border-t border-hair pt-2">
                <b>
                  {m.app} · {m.code}
                </b>
                <br />
                {m.capability && m.capability + " · "}
                {m.via
                  ? t("ideaGuide.via", { code: m.via })
                  : t(m.recorded ? "ideaGuide.known" : "ideaGuide.candidate")}
              </div>
            ))}
            <strong>{t("ideaGuide.workflow")}</strong>
            <p>
              {t(
                d.advice.scenario === "transfer"
                  ? "ideaGuide.align"
                  : d.advice.scenario === "continuity"
                    ? "ideaGuide.confirmScope"
                    : d.advice.multi
                      ? "ideaGuide.involve"
                      : "ideaGuide.single",
              )}
            </p>
            <strong>{t("ideaGuide.estimate")}</strong>
            {d.advice.size ? (
              <>
                <p className="font-bold">
                  {t("ideaGuide.rate", { range: { small: "5–20", medium: "20–60", large: "60–150" }[d.advice.size] })}
                </p>
                <p>{t("ideaGuide.basis", { n: d.advice.matches.length })}</p>
              </>
            ) : (
              <p>{t("ideaGuide.hold")}</p>
            )}
          </details>
        ) : null}
      </aside>
    </div>
  );
}
