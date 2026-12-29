import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { AssistantScope } from "../ai/assistantScope";
import { call } from "../../api";
import { AiMark } from "../../components/AiMark";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { People } from "./Access";
import { AddPanel } from "./AddPanel";
import { isWorking } from "./assistant";
import { useDoc } from "./documentText";
import { Guide } from "./Guide";
import { Intent } from "./Intent";
import { MaterialPage } from "./MaterialPage";
import {
  isPublish,
  useD,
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
import { hasPicture, workPage } from "./picture";
import { RequestPage } from "./RequestPage";
import { SourcePage } from "./SourcePage";
import { replyState } from "./talk";
import { TopicPage } from "./TopicPage";
import { Written } from "./Written";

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

/** L'AI sta leggendo, cercando, scrivendo il quadro o il documento, o scegliendo il nome. */
const working = (v?: View) =>
  !!v && ((v.space.naming && v.ai) || [...v.readings, ...v.lookups, v.picture, v.document].some(isWorking));
/** Una risposta arriva in pochi secondi, e chi l'ha chiesta la sta aspettando. */
const replying = (v?: View) => !!v?.replies.some((r) => replyState(r) === "running");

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
  const tr = useDoc();
  if (page === "people") return <People d={d} />;
  const written = <Written d={d} item={page === "document" ? item : undefined} noteKey={noteKey} />;
  if (page === "document") return written;
  if (page === "requests") {
    const entry = d.view.records.find((r) => r.id === item);
    if (entry) return <RequestPage key={entry.id} d={d} entry={entry} />;
    if (!item) return written;
  } else if (page === "sources") {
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
      <button type="button" className="btn ds-fit" onClick={() => d.go(page === "requests" ? "document" : page)}>
        {page === "requests" ? tr("back") : t(page === "sources" ? "back.sources" : "back.home")}
      </button>
    </div>
  );
}

function Tabs({ page, item, d, label }: { page: Page; item?: string; d: Desk; label: string }) {
  const t = useN();
  const current = page === "requests" ? "document" : page === "home" && item ? workPage(d) : page;
  const tabs = ["home", "sources", "document"] as const;
  return (
    <nav className="ds-tabs" aria-label={label}>
      {tabs.map((k) => (
        <button type="button" key={k} aria-pressed={current === k} onClick={() => d.go(k)}>
          {t(`tab.${k}`)}
        </button>
      ))}
    </nav>
  );
}

export function Workspace({ tenant, member, id, page, item }: Session & { id: string; page: Page; item?: string }) {
  const t = useD();
  const n = useN();
  const text = useT();
  const go = useNavigate();
  const cache = useQueryClient();
  const [adding, add] = useState<Adding>();
  const [msg, notice] = useState("");
  const [noteKey, renewNote] = useState(0);
  const [question, setQuestion] = useState("");
  const taken = useCallback(() => setQuestion(""), []);
  // Le voci di cui la persona ha scelto di parlare, e quelle che ha davanti: la chat le riceve con ogni domanda.
  const [points, setPoints] = useState<string[]>([]);
  const front = useRef<string[]>([]);
  const looking = useCallback((items: string[]) => void (front.current = items), []);
  const root = ["discovery", tenant, member, id];
  const view = useQuery({
    queryKey: root,
    queryFn: ({ signal }) => call<View>("GET", "/discovery/" + id, undefined, undefined, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: (q) => (replying(q.state.data) ? 1500 : working(q.state.data) ? 3000 : 10000),
    refetchOnWindowFocus: "always",
  });
  const mutation = useMutation({
    mutationFn: (ch: Change) => call<Result>("POST", "/discovery/" + id, { ...ch, tenant, rev: view.data?.space.rev }),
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
  const scope = v?.ai && !v.space.archived && !view.error && !adding ? [tenant, member, id].join(":") : "";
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
    add(undefined);
    notice("");
    mutation.reset();
    void go({ to: "/discovery", search: { id, view: to === "home" && !target ? undefined : to, item: target } });
    window.scrollTo(0, 0);
  }
  function writeNote(text = "") {
    if (text) seedNote(d, text);
    renewNote(noteKey + 1);
    open(workPage(d));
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
    adding: !!adding,
    ask: panel
      ? (text) => {
          setQuestion(text);
          panel.open();
        }
      : undefined,
    talk:
      panel && v.ai && h.access !== "read"
        ? (items) => {
            setPoints(items);
            panel.open();
          }
        : undefined,
    looking,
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
            {h.outside ? text("discovery.seenAsAdmin", { name: h.owner }) : t(h.access)}{" "}
            {h.archived && "· " + t("archived")}
          </span>
          <button type="button" className="ds-link" aria-pressed={page === "people"} onClick={() => open("people")}>
            {t("people")}
          </button>
        </div>
      </div>
      <div className="ds-line ds-top">
        <Intent d={d} />
        <div className="ds-flex">
          {panel && (
            <button className="btn" data-testid="discovery-guide" onClick={panel.open} type="button">
              <AiMark /> {t("guide")}
            </button>
          )}
          {d.edit && (
            <>
              {/* Sopra l'elenco del materiale i tre modi di aggiungerne ci sono già. */}
              {(page !== "sources" || item) && (
                <button
                  type="button"
                  className="btn"
                  aria-expanded={!!adding}
                  onClick={() => add(adding ? undefined : { kind: "menu" })}
                >
                  {n("addMaterial")}
                </button>
              )}
              {(page !== "home" || item || hasPicture(d)) && (
                <button type="button" className="btn" onClick={() => writeNote()}>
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
            key={scope}
            d={d}
            item={item}
            question={question}
            taken={taken}
            points={points}
            setPoints={setPoints}
            front={front}
            note={writeNote}
            close={panel.close}
          />,
          panel.host,
        )}
      <Tabs page={page} item={item} d={d} label={t("name")} />
      {msg && (
        <span className="ds-ok ds-fit" role="status">
          {msg}
        </span>
      )}
      <ErrorNote error={mutation.error} />
      {adding && d.edit && (
        <AddPanel key={adding.kind + (adding.people ?? "")} d={d} seed={adding} close={() => add(undefined)} />
      )}
      <NotebookPage d={d} page={page} item={item} noteKey={noteKey} />
    </div>
  );
}
