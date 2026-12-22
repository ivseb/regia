import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { call } from "../../api";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { Settings } from "./Access";
import { useD, day, url, type Change, type Index, type Result, type Session } from "./model";

/** L'elenco delle Discovery di cui si fa parte, con la creazione e le impostazioni di chi amministra. */
export function Directory({ tenant, member }: Session) {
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
