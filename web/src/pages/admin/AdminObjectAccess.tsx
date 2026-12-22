// La stessa verifica si apre dalla scheda della persona e dai ruoli sull'oggetto.
// I risultati si aggiornano dal servizio a ogni invio, anche con lo stesso filtro.
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { adminApi } from "../../api/adminApi";
import { api } from "../../api";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";

export function ObjectAccess({ member }: { member?: string }) {
  const t = useT();
  const [ref, setRef] = useState("");
  const [filter, setFilter] = useState("");
  const [term, setTerm] = useState("");
  const [check, setCheck] = useState<{ ref: string; filter: string; offset: number }>();
  useEffect(() => {
    const id = window.setTimeout(() => setTerm(ref.trim()), 250);
    return () => window.clearTimeout(id);
  }, [ref]);
  const suggestions = useQuery({
    queryKey: ["admin-object-find", term],
    queryFn: () => api.search(term, undefined, 6),
    enabled: !check && term.length >= 2 && term === ref.trim(),
    retry: false,
    gcTime: 0,
  });
  const result = useQuery({
    queryKey: ["admin-object-access", member, check],
    queryFn: () => adminApi.objectAccess(check!.ref, member, check!.filter, check!.offset),
    enabled: !!check,
    retry: false,
    gcTime: 0,
    staleTime: 0,
  });
  function verify(key: string, offset = 0) {
    if (!key.trim()) return;
    setRef(key.trim());
    if (check?.ref === key.trim() && check.offset === offset && check.filter === filter.trim()) void result.refetch();
    else setCheck({ ref: key.trim(), filter: filter.trim(), offset });
  }
  return (
    <section className="flex min-w-0 flex-col gap-2" data-testid="object-access">
      <SectionTitle>{t("configHub.indice.e.objectAccess.t")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">
        {member ? t("configHub.accessObject.single") : t("configHub.accessObject.all")}
      </p>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          verify(ref);
        }}
      >
        <label className="flex min-w-0 flex-1 basis-52 flex-col gap-1">
          <span className="label">{t("configHub.accessObject.item")}</span>
          <input
            className="field min-w-0"
            autoComplete="off"
            maxLength={100}
            data-testid="object-access-ref"
            value={ref}
            onChange={(e) => {
              setRef(e.target.value);
              setCheck(undefined);
            }}
          />
        </label>
        {!member && (
          <label className="flex min-w-0 flex-1 basis-48 flex-col gap-1">
            <span className="label">{t("configHub.accessObject.person")}</span>
            <input
              className="field min-w-0"
              autoComplete="off"
              maxLength={120}
              value={filter}
              onChange={(e) => {
                setFilter(e.target.value);
                setCheck(undefined);
              }}
            />
          </label>
        )}
        <button className="btn btn-primary touch-44" disabled={!ref.trim() || result.isFetching}>
          {t("configHub.accessObject.check")}
        </button>
      </form>
      {!check && term === ref.trim() && term.length >= 2 && !!suggestions.data?.items.length && (
        <ul className="m-0 list-none p-0">
          {suggestions.data.items
            .filter((el) => !!el.key)
            .map((el) => (
              <li key={el.id}>
                <button
                  type="button"
                  className="min-h-11 w-full border-b border-hair py-1 text-left text-accent [overflow-wrap:anywhere]"
                  onClick={() => verify(el.key)}
                >
                  <strong>{el.key}</strong> · {el.title}
                </button>
              </li>
            ))}
        </ul>
      )}
      {check && result.isFetching && <Loading />}
      {check && result.error && <ErrorNote error={result.error} />}
      {check && result.data && !result.isFetching && !result.error && (
        <div className="flex min-w-0 flex-col gap-2 [overflow-wrap:anywhere]" data-testid="object-access-results">
          <strong>
            {result.data.key} · {result.data.title}
          </strong>
          <small className="text-muted">{t("configHub.accessObject.scope")}</small>
          {!result.data.items.length && <span role="status">{t("configHub.accessObject.empty")}</span>}
          {result.data.items.map((row) => (
            <article key={row.member_id} className="border-t border-hair py-2">
              <strong>{row.name}</strong>
              <dl className={`my-1 grid grid-cols-1 gap-2 ${member ? "" : "sm:grid-cols-2 lg:grid-cols-4"}`}>
                {(["read", "write", "sign", "export"] as const).map((action) => {
                  const d = row[action];
                  return (
                    <div className="min-w-0" key={action}>
                      <dt className="text-[13px] font-semibold">{t(`configHub.accessObject.${action}`)}</dt>
                      <dd className="m-0 text-[13px]">
                        {d.reason !== "na" && (
                          <strong className={d.allowed ? "text-accent" : "text-muted"}>
                            {d.allowed ? t("configHub.accessObject.yes") : t("configHub.accessObject.no")} ·{" "}
                          </strong>
                        )}
                        {t(`configHub.accessObject.reason.${d.reason}` as Key)}
                        {d.detail && ` · ${d.detail}`}
                      </dd>
                    </div>
                  );
                })}
              </dl>
              <details className="my-1 border-t border-hair py-1 text-[13px]" data-testid="object-access-channels">
                <summary className="cursor-pointer py-1 font-semibold text-accent">
                  {t("configHub.accessObject.details")}
                </summary>
                <dl className="m-0 divide-y divide-hair">
                  {Object.entries(row.channels).map(([key, d]) => (
                    <div className="flex flex-wrap justify-between gap-1 py-1.5" key={key}>
                      <dt className="font-medium">{t(`configHub.accessObject.channel.${key}` as Key)}</dt>
                      <dd className="m-0">
                        {d.reason !== "na" && (
                          <strong>
                            {d.allowed ? t("configHub.accessObject.yes") : t("configHub.accessObject.no")} ·{" "}
                          </strong>
                        )}
                        {t(`configHub.accessObject.reason.${d.reason}` as Key)}
                      </dd>
                    </div>
                  ))}
                </dl>
                {!!row.fields.length && (
                  <>
                    <h3 className="mb-1 mt-2 text-[13px] font-semibold">{t("configHub.accessObject.fields")}</h3>
                    <dl className="m-0 divide-y divide-hair">
                      {row.fields.map(({ key, name, visible, write: d }) => (
                        <div className="flex flex-wrap justify-between gap-1 py-1.5" key={key}>
                          <dt>
                            {name}
                            {!visible && (
                              <span className="text-muted"> · {t("configHub.accessObject.hiddenField")}</span>
                            )}
                          </dt>
                          <dd className="m-0">
                            <strong>
                              {d.allowed ? t("configHub.accessObject.yes") : t("configHub.accessObject.no")} ·{" "}
                            </strong>
                            {t(`configHub.accessObject.reason.${d.reason}` as Key)}
                            {d.detail && ` · ${d.detail}`}
                          </dd>
                        </div>
                      ))}
                    </dl>
                  </>
                )}
              </details>
              {!!row.sources.length && (
                <small className="text-muted">
                  {t("configHub.accessObject.sources")} · {row.sources.join(" · ")}
                </small>
              )}
            </article>
          ))}
          {!member && (check.offset > 0 || result.data.more) && (
            <div className="flex flex-wrap gap-2">
              {check.offset > 0 && (
                <button
                  type="button"
                  className="btn"
                  onClick={() => verify(ref, Math.max(0, check.offset - result.data!.page_size))}
                >
                  {t("configHub.accessObject.prev")}
                </button>
              )}
              {result.data.more && (
                <button
                  type="button"
                  className="btn"
                  onClick={() => verify(ref, check.offset + result.data!.page_size)}
                >
                  {t("configHub.accessObject.next")}
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
