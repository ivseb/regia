import { useDoc } from "./documentText";
import type { Desk } from "./model";

/** Le richieste nate da questa Discovery, comprese le bozze che ancora non sono in Demand. */
export function Requests({ d }: { d: Desk }) {
  const t = useDoc();
  const { records, links } = d.view;
  if (!records.length) return null;
  return (
    <section className="ds-stack" data-testid="discovery-requests">
      <h2>{t("requests")}</h2>
      <div>
        {records.map((r) => {
          const link = links.find((l) => l.id === r.id);
          return (
            <button type="button" key={r.id} className="ds-trigger dn-row" onClick={() => d.go("requests", r.id)}>
              <strong>{r.content.title}</strong>
              <span className={"ds-pill " + (link ? "ds-ok" : "ds-warn")}>
                {link?.demand ? [link.demand, link.state].join(" · ") : t(link ? "request.sent" : "request.draft")}
              </span>
            </button>
          );
        })}
      </div>
    </section>
  );
}
