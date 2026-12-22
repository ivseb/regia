import { useContext, useEffect, useLayoutEffect, useState } from "react";
import { createPortal } from "react-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { AssistantScope } from "../ai/assistantScope";
import { call } from "../../api";
import { AiMark } from "../../components/AiMark";
import { ErrorNote, Loading } from "../../components/ui";
import { People } from "./Access";
import { AddPanel } from "./AddPanel";
import { Guide } from "./Guide";
import { MaterialPage } from "./MaterialPage";
import {
  isPublish,
  key as keyOf,
  useD,
  workPages,
  type Adding,
  type Change,
  type Desk,
  type Page,
  type Result,
  type Session,
  type View,
} from "./model";
import { useN } from "./notebook";
import { seedNote } from "./NoteForm";
import { NowPage } from "./NowPage";
import type { Draft } from "./Records";
import { SourcePage } from "./SourcePage";
import { TopicPage } from "./TopicPage";
import { WorkPage } from "./WorkPage";

/** Segna la Discovery come letta quando resta aperta sullo schermo. */
function useSeen(id: string, tenant: string, rev: number) {
  useEffect(() => {
    if (!rev) return;
    const ac = new AbortController();
    const timer = setTimeout(() => {
      if (document.visibilityState === "visible")
        void call("POST", "/discovery/" + id, { tenant, action: "seen", rev }, undefined, ac.signal).catch(() => {});
    }, 700);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [rev, id, tenant]);
}

/** Registra la chat di questa Discovery nel pannello dell'assistente, e la toglie quando si esce. */
function useGuidePanel(scope: string) {
  const panel = useContext(AssistantScope);
  const register = panel?.register;
  const close = panel?.close;
  useLayoutEffect(() => {
    if (!register || !scope) return;
    register(scope);
    return () => {
      register("");
      close?.();
    };
  }, [register, scope, close]);
  return register && scope ? panel : null;
}

function NotebookPage({ d, page, item, noteKey }: { d: Desk; page: Page; item?: string; noteKey: number }) {
  const t = useN();
  if (page === "people") return <People d={d} />;
  if (page === "sources") {
    const source = d.view.sources.find((s) => s.id === item);
    if (source) return <SourcePage key={source.id} d={d} source={source} />;
    if (!item) return <MaterialPage d={d} />;
  } else {
    const topic = d.view.topics.find((x) => x.id === item);
    if (topic) return <TopicPage key={topic.id} d={d} topic={topic} />;
    if (!item) return <NowPage d={d} noteKey={noteKey} />;
  }
  return (
    <div className="ds-stack">
      <p role="status">{t("missing")}</p>
      <button type="button" className="btn ds-fit" onClick={() => d.go(page)}>
        {t(page === "sources" ? "back.sources" : "back.home")}
      </button>
    </div>
  );
}

function Tabs({ page, d, label }: { page: Page; d: Desk; label: string }) {
  const t = useN();
  const current = page === "people" ? "" : workPages.includes(page) ? "work" : page;
  const tabs = [
    ["home", "home"],
    ["sources", "sources"],
    ["work", "vision"],
  ] as const;
  return (
    <nav className="ds-tabs" aria-label={label}>
      {tabs.map(([k, to]) => (
        <button type="button" key={k} aria-pressed={current === k} onClick={() => d.go(to)}>
          {t(`tab.${k}`)}
        </button>
      ))}
    </nav>
  );
}

export function Workspace({ tenant, member, id, page, item }: Session & { id: string; page: Page; item?: string }) {
  const t = useD();
  const n = useN();
  const go = useNavigate();
  const cache = useQueryClient();
  const [draft, write] = useState<{ value: Draft; base: number }>();
  const [adding, add] = useState<Adding>();
  const [msg, notice] = useState("");
  const [noteKey, renewNote] = useState(0);
  const root = ["discovery", tenant, member, id];
  const view = useQuery({
    queryKey: root,
    queryFn: ({ signal }) => call<View>("GET", "/discovery/" + id, undefined, undefined, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: 10000,
    refetchOnWindowFocus: "always",
  });
  const mutation = useMutation({
    mutationFn: (ch: Change) =>
      call<Result>("POST", "/discovery/" + id, { ...ch, tenant, rev: draft?.base ?? view.data?.space.rev }),
    onSuccess: async (r, ch) => {
      if (ch.action === "end_override") {
        cache.removeQueries({ queryKey: root });
        void go({ to: "/discovery", search: {} });
        return;
      }
      await view.refetch();
      notice([t("saved"), ...(r.requests ?? []), r.project].filter(Boolean).join(" · "));
      await cache.invalidateQueries({ queryKey: ["discovery", tenant, member, "index"] });
    },
  });
  const v = view.data;
  const scope = v?.ai && !v.space.archived && !view.error && !adding && !draft ? [tenant, member, id].join(":") : "";
  const panel = useGuidePanel(scope);
  useSeen(id, tenant, v?.space.unread && !view.error ? v.space.rev : 0);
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
  function open(to: Page, target?: string) {
    write(undefined);
    add(undefined);
    notice("");
    mutation.reset();
    void go({ to: "/discovery", search: { id, view: to === "home" && !target ? undefined : to, item: target } });
    window.scrollTo(0, 0);
  }
  function edit(value: Draft) {
    const kind = value.kind;
    open(kind === "candidate" ? "candidates" : kind === "decision" || kind === "question" ? "questions" : kind);
    write({ value, base: v!.space.rev });
  }
  function writeNote(text = "") {
    if (text) {
      seedNote(d, text);
      renewNote(noteKey + 1);
    }
    open("home");
    requestAnimationFrame(() => document.getElementById("discovery-note")?.focus());
  }
  const h = v.space;
  const d: Desk = {
    view: v,
    tenant,
    member,
    now: view.dataUpdatedAt,
    manage: h.access === "owner" || h.access === "admin",
    publish: isPublish(h.access),
    edit: h.access !== "read" && !h.archived,
    busy: mutation.isPending,
    go: open,
    add,
    save: (ch, after) => {
      notice("");
      mutation.mutate(ch, { onSuccess: (r) => after?.(r) });
    },
  };
  return (
    <div className="ds" data-testid="discovery">
      <div className="ds-line">
        {back}
        <div className="ds-flex">
          <span className="ds-meta">
            {t(h.access)} {h.archived && "· " + t("archived")}
          </span>
          <button type="button" className="ds-link" aria-pressed={page === "people"} onClick={() => open("people")}>
            {t("people")}
          </button>
          {h.access === "admin" && (
            <button type="button" className="ds-link" onClick={() => d.save({ action: "end_override" })}>
              {t("end")}
            </button>
          )}
        </div>
      </div>
      <div className="ds-line">
        <div>
          <h1>{h.title}</h1>
          <p>{h.goal}</p>
        </div>
        <div className="ds-flex">
          {panel && (
            <button className="btn" data-testid="discovery-guide" onClick={panel.open} type="button">
              <AiMark /> {t("guide")}
            </button>
          )}
          {d.edit && !draft && (
            <>
              <button
                type="button"
                className="btn"
                aria-expanded={!!adding}
                onClick={() => add(adding ? undefined : { kind: "menu" })}
              >
                {n("add")}
              </button>
              {(page !== "home" || item) && (
                <button type="button" className="btn btn-primary" onClick={() => writeNote()}>
                  {n("note.write")}
                </button>
              )}
            </>
          )}
        </div>
      </div>
      {panel?.host &&
        createPortal(
          <Guide
            key={[scope, h.rev, h.access, v.sources.map(keyOf).join(","), v.repositories?.join(",")].join(":")}
            d={d}
            go={open}
            edit={edit}
            note={writeNote}
            close={panel.close}
          />,
          panel.host,
        )}
      <Tabs page={page} d={d} label={t("name")} />
      {msg && (
        <span className="ds-ok ds-fit" role="status">
          {msg}
        </span>
      )}
      <ErrorNote error={mutation.error} />
      {adding && d.edit && (
        <AddPanel key={adding.kind + (adding.people ?? "")} d={d} seed={adding} close={() => add(undefined)} />
      )}
      {workPages.includes(page) ? (
        <WorkPage d={d} page={page} draft={draft} edit={edit} close={() => write(undefined)} />
      ) : (
        <NotebookPage d={d} page={page} item={item} noteKey={noteKey} />
      )}
    </div>
  );
}
