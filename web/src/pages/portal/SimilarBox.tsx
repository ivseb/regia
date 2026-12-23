import { useEffect, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { catalogApi } from "../../api/portalCatalogApi";
import { reportApi } from "../../api/reportApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { usePortalPhase } from "./PortalForm";

/** «Richieste simili già aperte»: si cerca mentre si scrive il titolo (con una pausa); «È questa» aggiunge un voto e un
 *  commento. Fuori dal portale (`inside`) la richiesta si apre, perché chi lavora in Regia la può leggere tutta. */
export function SimilarBox({ text, onLeave, inside }: { text: string; onLeave?: () => void; inside?: boolean }) {
  const t = useT();
  const phaseName = usePortalPhase();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [typed, setTyped] = useState(text);
  const [no, setNo] = useState<string[]>([]);
  useEffect(() => {
    const id = window.setTimeout(() => setTyped(text), 400);
    return () => window.clearTimeout(id);
  }, [text]);
  const q = typed.trim();
  const found = useQuery({
    queryKey: ["portal", "similar", q],
    queryFn: () => reportApi.similar(q),
    enabled: q.length >= 8,
    staleTime: 30_000,
  });
  const support = useMutation({
    mutationFn: (key: string) => catalogApi.support(key, t("work.catalogo.supportText")),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["portal"] });
      onLeave?.();
      navigate({ to: "/portal/requests/$key", params: { key: r.key } });
    },
  });
  const items = (q.length >= 8 ? (found.data?.items ?? []) : []).filter((r) => !no.includes(r.key));
  // Di una richiesta che la persona non può leggere si dice soltanto che esiste.
  const others = q.length >= 8 && !!found.data?.others;
  if (items.length === 0 && !others) return null;
  return (
    <section aria-label={t("todo.portal.similarTitle")} className="flex flex-col gap-2 border border-hair p-3">
      <h3 className="m-0 text-[14px] font-bold">{t("todo.portal.similarTitle")}</h3>
      {items.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t(inside ? "todo.portal.similarHint" : "work.catalogo.similarHint")}
        </p>
      )}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {items.map((r) => (
            <li key={r.key} className="flex flex-col gap-1 border-t border-hair py-2">
              <span className="flex flex-wrap items-baseline gap-x-2.5">
                <span className="font-mono text-[12px] text-accent">{r.key}</span>
                <span className="min-w-0 flex-1 font-semibold">{r.title}</span>
                <span className="text-[12px] text-muted">{phaseName(r.phase)}</span>
              </span>
              <span className="flex flex-wrap gap-2">
                {inside ? (
                  <Link to="/e/$key" params={{ key: r.key }} className="btn no-underline" onClick={onLeave}>
                    {t("todo.portal.similarOpen", { key: r.key })}
                  </Link>
                ) : r.mine ? (
                  <Link
                    to="/portal/requests/$key"
                    params={{ key: r.key }}
                    className="btn no-underline"
                    onClick={onLeave}
                  >
                    {t("todo.portal.similarOpen", { key: r.key })}
                  </Link>
                ) : (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={support.isPending}
                    onClick={() => support.mutate(r.key)}
                  >
                    {t("work.catalogo.itIsThis")}
                    <span className="sr-only"> {r.key}</span>
                  </button>
                )}
                <button type="button" className="btn" onClick={() => setNo([...no, r.key])}>
                  {t("work.catalogo.notThis")}
                  <span className="sr-only"> {r.key}</span>
                </button>
              </span>
            </li>
          ))}
        </ul>
      )}
      {others && <p className="m-0 text-[13px]">{t("todo.portal.similarOthers")}</p>}
      <ErrorNote error={support.error} />
    </section>
  );
}
