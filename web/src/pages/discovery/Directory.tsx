import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { call } from "../../api";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { NewDiscovery } from "./NewDiscovery";
import { useD, day, url, type Head, type Index, type Session } from "./model";

function Row({ head: s }: { head: Head }) {
  const t = useD();
  return (
    <Link className="ds-line ds-trigger" to="/discovery" search={{ id: s.id }}>
      <span>
        <strong>{s.title}</strong> {s.unread && <span className="ds-pill">{t("unread")}</span>}
        <small>{s.goal}</small>
      </span>
      <span className="ds-meta">
        {day(s.changed)} · {s.outside ? s.owner : t(s.access)}
        {s.archived && " · " + t("archived")} →
      </span>
    </Link>
  );
}

/** L'elenco delle Discovery di cui si fa parte, con la creazione; chi amministra trova sotto quelle degli altri. */
export function Directory({ tenant, member }: Session) {
  const t = useD();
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
  const data = index.data;
  const shown = data?.items.slice(0, 50) ?? [];
  const mine = shown.filter((s) => !s.outside),
    others = shown.filter((s) => s.outside);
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
            session={{ tenant, member }}
            begun={() => newForm(true)}
            close={alone ? undefined : () => newForm(false)}
          />
        )}
        <ErrorNote error={index.error} />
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
            {!!mine.length && (
              <section>
                {mine.map((s) => (
                  <Row key={s.id} head={s} />
                ))}
              </section>
            )}
            {!!others.length && (
              <section data-testid="discovery-others">
                <h2>{t("others")}</h2>
                <small>{t("othersHint")}</small>
                {others.map((s) => (
                  <Row key={s.id} head={s} />
                ))}
              </section>
            )}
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
