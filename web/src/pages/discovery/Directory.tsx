import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { call } from "../../api";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { NewDiscovery } from "./NewDiscovery";
import { useD, day, url, type Change, type Index, type Result, type Session } from "./model";

/** L'elenco delle Discovery di cui si fa parte, con la creazione. */
export function Directory({ tenant, member }: Session) {
  const t = useD(),
    go = useNavigate(),
    cache = useQueryClient();
  const [offset, setOffset] = useState(0);
  const [show, newForm] = useState(false),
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
    mutationFn: (ch: Change) => call<Result>("POST", "/discovery", { ...ch, tenant }),
    onSuccess(r) {
      void cache.invalidateQueries({ queryKey: ["discovery", tenant] });
      void cache.invalidateQueries({ queryKey: ["me"] });
      void go({ to: "/discovery", search: { id: r.id } });
    },
  });
  const data = index.data;
  // Senza nessuna Discovery non c'è niente da cercare: si comincia subito dalla prima.
  const alone = !!data && !data.items.length && !filter && !query && !offset;
  return (
    <>
      <PageHeader path="Regia" title={t("name")} />
      <div className="ds" data-testid="discovery">
        <div className="ds-line">
          <p>{t("intro")}</p>
          {data?.create && !alone && (
            <button type="button" className="btn btn-primary" onClick={() => newForm(!show)}>
              + {t("new")}
            </button>
          )}
        </div>
        {(show || (alone && data?.create)) && (
          <NewDiscovery
            busy={save.isPending}
            save={(ch) => save.mutate(ch)}
            close={alone ? undefined : () => newForm(false)}
          />
        )}
        <ErrorNote error={save.error ?? index.error} />
        {data && !alone && (
          <input
            type="search"
            aria-label={t("search")}
            className="field"
            placeholder={t("search")}
            value={query}
            onChange={(ev) => setQ(ev.target.value)}
          />
        )}
        {index.isPending && <Loading />}
        {data && !index.error && (
          <>
            {!data.items.length && (!alone || !data.create) && (
              <div className="ds-focus">{t(alone ? "empty" : "noMatch")}</div>
            )}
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
          </>
        )}
      </div>
    </>
  );
}
