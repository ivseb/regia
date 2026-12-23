// Ciò che dice l'ultimo rilascio e che non coincide con ciò che vale: Regia aggiorna il resto da sola, qui chiede perché
// qualcuno aveva scritto altro o perché un rischio risulterebbe più basso.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { reachApi, type Difference } from "../../api/reachApi";
import { useReload } from "./data";
import { Installs } from "./Installs";
import { reachText } from "./parts";

type Props = { canManage: boolean; onSaved: (n: number) => void };

export function Differences({ items, ...rest }: Props & { items: Difference[] }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-3" aria-label={t("reach.x.title")} data-testid="reach-differences">
      <div>
        <h2 className="m-0 text-[17px] font-semibold">{t("reach.x.title")}</h2>
        <p className="m-0 max-w-2xl text-muted">{t("reach.x.intro")}</p>
      </div>
      <ul className="m-0 flex list-none flex-col gap-4 p-0">
        {items.map((d) => (
          <DifferenceCard key={d.key} d={d} {...rest} />
        ))}
      </ul>
    </section>
  );
}

function DifferenceCard({ d, canManage, onSaved }: Props & { d: Difference }) {
  const t = useT();
  const reload = useReload();
  const [left, setLeft] = useState<Set<string>>(new Set());
  const ids = d.items.map((i) => i.id).filter((id) => !left.has(id));
  const settle = useMutation({
    mutationFn: (answer: "accept" | "same" | "keep") => reachApi.settle(d.key, ids, answer),
    onSuccess: (r, answer) => {
      if (answer !== "keep") onSaved(r.count);
      reload();
    },
  });
  const toggle = (id: string) =>
    setLeft((s) => {
      const next = new Set(s);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const busy = settle.isPending || ids.length === 0;
  return (
    <li
      className={`flex flex-col gap-3 border border-l-2 border-hair p-4 ${d.opens ? "border-l-danger" : "border-l-flag"}`}
      data-testid="reach-difference"
    >
      <Facts d={d} />
      <p className={`m-0 ${d.opens ? "font-semibold text-danger" : "text-muted"}`}>
        {t(d.opens ? "reach.x.opens" : d.platform_new ? "reach.x.newName" : "reach.x.closes")}
      </p>
      <Installs items={d.items} left={left} onToggle={canManage && d.items.length > 1 ? toggle : undefined} />
      {canManage && (
        <div className="flex flex-wrap gap-2">
          {d.platform_new && (
            <button type="button" className="btn" disabled={busy} onClick={() => settle.mutate("same")}>
              {t("reach.x.same")}
            </button>
          )}
          <button type="button" className="btn" disabled={busy} onClick={() => settle.mutate("accept")}>
            {t("reach.x.accept", { count: ids.length })}
          </button>
          <button type="button" className="btn btn-quiet" disabled={busy} onClick={() => settle.mutate("keep")}>
            {t("reach.x.keep")}
          </button>
        </div>
      )}
      <ErrorNote error={settle.error} />
    </li>
  );
}

/** Ogni passaggio su due righe: che cosa risulta oggi, che cosa dice l'ultimo rilascio. */
function Facts({ d }: { d: Difference }) {
  const t = useT();
  const rows = d.changes.map((c) => ({
    now: reachText(c.from),
    said: c.gone ? t("reach.x.gone") : reachText(c.to),
  }));
  if (d.platform_to)
    rows.push({ now: t("reach.x.on", { name: d.platform_from }), said: t("reach.x.on", { name: d.platform_to }) });
  return (
    <div className="flex flex-col gap-2">
      {rows.map((r) => (
        <dl key={`${r.now} ${r.said}`} className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-0.5">
          <dt className="text-muted">{t("reach.x.now")}</dt>
          <dd className="m-0 [overflow-wrap:anywhere]">{r.now}</dd>
          <dt className="text-muted">{t("reach.x.said")}</dt>
          <dd className="m-0 font-semibold [overflow-wrap:anywhere]">{r.said}</dd>
        </dl>
      ))}
    </div>
  );
}
