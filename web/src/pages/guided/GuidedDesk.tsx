import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { ErrorNote } from "../../components/ui";
import { guidedApi, type GuideIndex, type TalkFile } from "../../api/guidedApi";
import { TalkStart } from "./TalkStart";
import { useGuidedAssistant } from "./useGuidedAssistant";
import { GuidedEditor } from "./GuidedEditor";
import "./guided.css";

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
    queryFn: ({ signal }) => guidedApi.get(id, signal),
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: true,
    refetchInterval: 30000,
  });
  const assistant = useGuidedAssistant(tenant);
  const [first, setFirst] = useState<{ file?: TalkFile }>();
  const [alone, writeAlone] = useState(false);
  const start = useMutation({
    mutationFn: ({ existing, file }: { existing?: boolean; file?: TalkFile }) =>
      guidedApi.start(
        tenant,
        existing
          ? { request: request.trim() }
          : { text: idea.trim() || t("ideaGuide.talk.fromFile", { name: file?.name ?? "" }) },
      ),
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
        <GuidedEditor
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
