import { DiscoveryText } from "./DiscoveryText";
import { AssistantScope } from "../ai/assistantScope";
import { Guide } from "./Guide";
import { createPortal } from "react-dom";
import { AiMark } from "../../components/AiMark";
import { useContext, useLayoutEffect, useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { call } from "../../api";
import { useMe, PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import {
  key as keyOf,
  useD,
  day,
  pages,
  isPublish,
  url,
  type Index,
  type Result,
  type Change,
  type View,
  type Page,
  type Desk,
  type Label,
} from "./model";
import { SourceForm, SourceRow, Editor, RecordCard, type Draft } from "./Records";
import { People, Settings } from "./Access";
import { Initiatives } from "./Initiatives";
import { Assistant } from "./Assistant";
import "./discovery.css";

type Session = { tenant: string; member: string };
export default function Discovery({ id }: { id?: string }) {
  const me = useMe().data?.active_tenant;
  if (!me) return <Loading />;
  const session = { tenant: me.tenant_id, member: me.member_id };
  const k = [session.tenant, session.member, id].join(":");
  return id ? <Workspace key={k} {...session} id={id} /> : <Directory key={k} {...session} />;
}
function Directory({ tenant, member }: Session) {
  const t = useD(),
    go = useNavigate(),
    cache = useQueryClient();
  const [offset, setOffset] = useState(0);
  const [title, setTitle] = useState(""),
    [text, setText] = useState(""),
    [show, newForm] = useState(false),
    [query, setQ] = useState(""),
    [filter, search] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => {
      search(query);
      setOffset(0);
    }, 240);
    return () => clearTimeout(timer);
  }, [query]);
  const index = useQuery({
    queryKey: ["discovery", tenant, member, "index", filter, offset],
    queryFn: ({ signal }) =>
      call<Index>("GET", url + "?q=" + encodeURIComponent(filter) + "&offset=" + offset, undefined, undefined, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: 15000,
  });
  const save = useMutation({
    mutationFn: (ch: Change) =>
      call<Result>("POST", "/discovery" + (ch.action === "override" ? "/" + ch.id : ""), { ...ch, tenant }),
    onSuccess(r, ch) {
      void cache.invalidateQueries({ queryKey: ["discovery", tenant] });
      void cache.invalidateQueries({ queryKey: ["me"] });
      if (ch.action === "create" || ch.action === "override") void go({ to: "/discovery", search: { id: r.id } });
    },
  });
  const data = index.data;
  return (
    <>
      <PageHeader path="Regia" title={t("name")} />
      <div className="ds" data-testid="discovery">
        <div className="ds-line">
          <p>{t("intro")}</p>
          {data?.create && (
            <button type="button" className="btn btn-primary" onClick={() => newForm(!show)}>
              + {t("new")}
            </button>
          )}
        </div>
        {show && (
          <form
            className="ds-card ds-stack"
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate({ action: "create", title, text });
            }}
          >
            <h2>{t("new")}</h2>
            <label>
              {t("title")}
              <input
                className="field"
                maxLength={160}
                required
                value={title}
                onChange={(ev) => setTitle(ev.target.value)}
              />
            </label>
            <label>
              {t("goal")}
              <textarea
                className="field"
                rows={3}
                maxLength={2400}
                required
                value={text}
                onChange={(ev) => setText(ev.target.value)}
              />
            </label>
            <div className="ds-flex">
              <button className="btn btn-primary" disabled={save.isPending || !title.trim() || !text.trim()}>
                {t("create")}
              </button>
              <button type="button" className="btn" onClick={() => newForm(false)}>
                {t("cancel")}
              </button>
            </div>
          </form>
        )}
        <ErrorNote error={save.error ?? index.error} />
        <input
          type="search"
          aria-label={t("search")}
          className="field"
          placeholder={t("search")}
          value={query}
          onChange={(ev) => setQ(ev.target.value)}
        />
        {index.isPending && <Loading />}
        {data && !index.error && (
          <>
            {!data.items.length && <div className="ds-focus">{t("empty")}</div>}
            <section>
              {data.items.slice(0, 50).map((s) => (
                <Link className="ds-line ds-trigger" key={s.id} to="/discovery" search={{ id: s.id }}>
                  <span>
                    <strong>{s.title}</strong> {s.unread && <span className="ds-pill">{t("unread")}</span>}
                    <small>{s.goal}</small>
                  </span>
                  <span className="ds-meta">
                    {day(s.changed)} · {t(s.archived ? "archived" : s.access)} →
                  </span>
                </Link>
              ))}
            </section>
            <div className="ds-flex">
              {offset > 0 && (
                <button className="ds-link" onClick={() => setOffset(Math.max(0, offset - 50))}>
                  ← {t("previous")}
                </button>
              )}
              {data.items.length > 50 && (
                <button className="ds-link" onClick={() => setOffset(offset + 50)}>
                  {t("nextPage")} →
                </button>
              )}
            </div>
            {save.isSuccess && <span role="status">{t("saved")}</span>}
            {data.admin && <Settings data={data} busy={save.isPending} save={(ch) => save.mutate(ch)} />}
          </>
        )}
      </div>
    </>
  );
}
function Overview({ d, open }: { d: Desk; open: (p: Page) => void }) {
  const t = useD(),
    v = d.view;
  const vision = v.records.find((n) => n.kind === "vision"),
    ideas = v.records.filter((n) => n.kind === "candidate"),
    questions = v.records.filter((n) => n.kind === "question" && !n.content.confirmed);
  const [next, label]: [Page, Label] = !v.sources.length
    ? ["sources", "first"]
    : !vision
      ? ["vision", "nextVision"]
      : questions.length
        ? ["questions", "nextQuestion"]
        : ideas.length
          ? ["candidates", "nextDemand"]
          : ["candidates", "nextCandidate"];
  return (
    <div className="ds-stack">
      <section className="ds-focus ds-stack">
        <span className="ds-meta">{t("next")}</span>
        <h2>{t(label)}</h2>
        {vision ? <DiscoveryText text={vision.content.body.slice(0, 420)} /> : <p>{v.space.goal}</p>}
        <button className="ds-link ds-fit" onClick={() => open(next)}>
          {t(next)} →
        </button>
      </section>
      {!!questions.length && (
        <>
          <h3>{t("questions")}</h3>
          {questions.slice(0, 3).map((q) => (
            <button className="ds-trigger ds-line" key={q.id} onClick={() => open("questions")}>
              {q.content.title} →
            </button>
          ))}
        </>
      )}
      {!!ideas.length && (
        <>
          <h3>{t("candidates")}</h3>
          {ideas.map((i) => {
            const l = v.links.find((k) => k.id === i.id);
            return (
              <button className="ds-line ds-trigger" key={i.id} onClick={() => open("candidates")}>
                <strong>{i.content.title}</strong>
                <span className="ds-pill">{l ? l.demand + " · " + l.state : t("candidate")}</span>
              </button>
            );
          })}
        </>
      )}
      {!!v.sources.length && (
        <>
          <h3>{t("recent")}</h3>
          {v.sources.slice(0, 3).map((f) => (
            <SourceRow key={f.id} d={d} f={f} />
          ))}
        </>
      )}
    </div>
  );
}
function Workspace({ tenant, member, id }: Session & { id: string }) {
  const t = useD(),
    go = useNavigate(),
    cache = useQueryClient();
  const [page, tab] = useState<Page>("home"),
    [draft, write] = useState<Draft>(),
    [adding, add] = useState(false),
    [msg, notice] = useState("");
  const panel = useContext(AssistantScope);
  const [note, setNote] = useState("");
  const [launch, setLaunch] = useState<string>();
  const [base, setBase] = useState<number>();
  const [evidenceHost, setEvidenceHost] = useState<HTMLDivElement | null>(null);
  const [answerHost, host] = useState<HTMLDivElement | null>(null);
  const topic = ["discovery", tenant, member, id];
  const view = useQuery({
    queryKey: topic,
    queryFn: ({ signal }) => call<View>("GET", url + "/" + id, undefined, undefined, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: 10000,
    refetchOnWindowFocus: "always",
  });
  const mutation = useMutation({
    mutationFn: (ch: Change) =>
      call<Result>("POST", "/discovery/" + id, { ...ch, tenant, rev: base ?? view.data?.space.rev }),
    onSuccess: async (r, ch) => {
      if (ch.action === "end_override") {
        cache.removeQueries({ queryKey: topic });
        void go({ to: "/discovery", search: {} });
        return;
      }
      await view.refetch();
      notice(r.duplicate ? t("duplicate") : [t("saved"), ...(r.requests ?? []), r.project].filter(Boolean).join(" · "));
      await cache.invalidateQueries({ queryKey: ["discovery", tenant, member, "index"] });
    },
  });
  function close() {
    write(undefined);
    setNote("");
    add(false);
    setBase(undefined);
  }
  function open(p: Page) {
    setLaunch(undefined);
    tab(p);
    close();
    notice("");
    mutation.reset();
  }
  function edit(x: Draft) {
    open(x.kind === "candidate" ? "candidates" : x.kind === "decision" || x.kind === "question" ? "questions" : x.kind);
    setBase(view.data?.space.rev);
    write(x);
  }
  function newSource(seed = "") {
    open("sources");
    setBase(view.data?.space.rev);
    setNote(seed);
    add(true);
  }
  const v = view.data;
  const register = panel?.register;
  const scope =
    register && v?.ai && !v.space.archived && !view.error && !adding && !draft ? [tenant, member, id].join(":") : "";
  const closePanel = panel?.close;
  useLayoutEffect(() => {
    if (!register || !scope) return;
    register(scope);
    return () => {
      register("");
      closePanel?.();
    };
  }, [register, scope, closePanel]);
  const seen = v?.space.unread && !view.error ? v.space.rev : 0;
  useEffect(() => {
    if (!seen) return;
    const ac = new AbortController();
    const timer = setTimeout(() => {
      if (document.visibilityState === "visible")
        void call("POST", "/discovery/" + id, { tenant, action: "seen", rev: seen }, undefined, ac.signal).catch(
          () => {},
        );
    }, 700);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [seen, id, tenant, member]);
  const back = (
    <Link to="/discovery" search={{}} className="ds-link">
      ← {t("back")}
    </Link>
  );
  if (view.error || !v)
    return (
      <div className="ds">
        {back}
        {view.error ? <ErrorNote error={view.error} /> : <Loading />}
      </div>
    );
  const h = v.space;
  const d: Desk = {
    view: v,
    tenant,
    member,
    manage: h.access === "owner" || h.access === "admin",
    publish: isPublish(h.access),
    edit: h.access !== "read" && !h.archived,
    busy: mutation.isPending,
    afterSource: (ref) => {
      open("vision");
      setLaunch(ref);
    },
    save: (ch, after) => {
      notice("");
      mutation.mutate(ch, { onSuccess: (r) => after?.(r) });
    },
  };
  const records = v.records.filter((n) =>
    page === "questions" ? n.kind === "question" || n.kind === "decision" : n.kind === page,
  );
  const mode =
    page === "questions"
      ? "interview"
      : page === "candidates"
        ? "candidate"
        : page === "analysis" || page === "vision"
          ? page
          : "ask";
  const side = !adding && !draft && !h.archived && page !== "people" && page !== "sources";
  const nextKind = page === "questions" ? "question" : page === "vision" ? "vision" : "analysis";
  const stale = base !== undefined && base !== h.rev;
  return (
    <div className="ds" data-testid="discovery">
      <div className="ds-line">
        {back}
        <span className="ds-meta">
          {t("inviteOnly")} · {t(h.access)} {h.archived && t("archived")}
        </span>
        {h.access === "admin" && (
          <button className="ds-link" onClick={() => d.save({ action: "end_override" })}>
            {t("end")}
          </button>
        )}
      </div>
      <div className="ds-line">
        <h1>{h.title}</h1>
        <div className="ds-flex">
          {scope && panel && (
            <button className="btn" data-testid="discovery-guide" onClick={panel.open} type="button">
              <AiMark /> {t("guide")}
            </button>
          )}
          {d.edit && !adding && !draft && (
            <button type="button" className="btn btn-primary" onClick={() => newSource()}>
              + {t("newSource")}
            </button>
          )}
        </div>
      </div>
      {scope &&
        panel?.host &&
        createPortal(
          <Guide
            key={[scope, h.rev, h.access, v.sources.map(keyOf).join(","), v.repositories?.join(",")].join(":")}
            d={d}
            go={open}
            edit={edit}
            note={newSource}
            close={panel.close}
          />,
          panel.host,
        )}
      <nav className="ds-tabs" aria-label={t("name")}>
        {pages.map((k) => (
          <button type="button" key={k} aria-pressed={page === k} onClick={() => open(k)}>
            {t(k)}
            {k === "sources"
              ? " · " + v.sources.length
              : k === "candidates"
                ? " · " + v.records.filter((n) => n.kind === "candidate").length
                : ""}
          </button>
        ))}
      </nav>
      {msg && (
        <span className="ds-ok ds-fit" role="status">
          {msg}
        </span>
      )}
      <ErrorNote error={mutation.error} />
      {stale && <strong role="alert">{t("dirty")}</strong>}
      <div className={side ? "ds-layout" : "ds-stack"}>
        <div className="ds-stack">
          {side && <div ref={host} className="ds-ai-result" />}
          {draft ? (
            <Editor d={{ ...d, busy: d.busy || stale }} draft={draft} close={close} />
          ) : adding ? (
            <SourceForm seed={note} d={{ ...d, busy: d.busy || stale }} close={close} />
          ) : page === "home" ? (
            <>
              <Overview d={d} open={open} />
              {side && v.ai && <div ref={setEvidenceHost} />}
            </>
          ) : page === "people" ? (
            <People d={d} />
          ) : page === "candidates" ? (
            <Initiatives d={d} edit={edit} key={h.rev} />
          ) : page === "sources" ? (
            <>
              <h2>{t("sources")}</h2>
              {!v.sources.length && <p>{t("sourceHint")}</p>}
              {v.sources.map((f) => (
                <SourceRow key={keyOf(f)} f={f} d={d} />
              ))}
            </>
          ) : (
            <>
              <div className="ds-line">
                <h2>{t(page)}</h2>
                <div className="ds-flex">
                  {d.edit && (page !== "vision" || !records.length) && (
                    <button className="btn" onClick={() => edit({ kind: nextKind })}>
                      + {t(nextKind)}
                    </button>
                  )}
                  {d.edit && page === "questions" && (
                    <button className="btn" onClick={() => edit({ kind: "decision" })}>
                      + {t("decision")}
                    </button>
                  )}
                </div>
              </div>
              <p>{t(page === "vision" ? "visionHint" : page === "questions" ? "questionHint" : "analysisHint")}</p>
              {records.map((n) => (
                <RecordCard key={n.id} item={n} d={d} edit={edit} />
              ))}
            </>
          )}
        </div>
        {side && (
          <Assistant
            key={[
              page,
              h.rev,
              h.access,
              v.sources.map(keyOf).join(","),
              v.ai,
              v.knowledge,
              v.architecture,
              v.repositories?.join(","),
            ].join(":")}
            launch={launch}
            consume={() => setLaunch(undefined)}
            d={d}
            edit={edit}
            mode={mode}
            host={answerHost}
            evidenceHost={evidenceHost}
          />
        )}
      </div>
    </div>
  );
}
