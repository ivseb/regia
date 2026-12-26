import type { ReachApp } from "../../api/discoveryAssistantApi";
import { useR } from "./reach";
import { roads } from "./reachPath";

function Card({ app }: { app: ReachApp }) {
  const t = useR();
  const tone =
    app.verdict === "change" || app.verdict === "ask" ? "ds-warn" : app.verdict === "same" ? "ds-ok" : "ds-meta";
  return (
    <div className={"dn-stop" + (app.level ? "" : " dn-start")} data-testid="reach-app">
      <strong>{app.name}</strong>
      {!app.level && <small>{t("isStart")}</small>}
      {(app.verdict || !app.code) && (
        <span>
          <span className={tone}>{t(app.verdict || "unread")}</span> {app.note}
        </span>
      )}
      {(app.verdict === "ask" || app.verdict === "unread") && app.team && (
        <small>{t("askTeam", { team: app.team })}</small>
      )}
      {(app.answer || !!app.evidence?.length) && (
        <details>
          <summary aria-label={t("whyOf", { name: app.name })}>{t("why")}</summary>
          {app.answer && <p>{app.answer}</p>}
          <ul>
            {app.evidence?.map((x, i) => (
              <li key={i}>
                {x.shows}{" "}
                <a href={x.url} target="_blank" rel="noreferrer" className="ds-link">
                  {x.file}:{x.line}
                </a>
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}

/** Le applicazioni in colonne: da dove si parte e poi una strada per ogni collegamento che ne esce. */
export function ReachMap({ apps }: { apps: ReachApp[] }) {
  return (
    <div className="dn-roads">
      {roads(apps).map((road) => (
        <ol key={road[0].id}>
          {road.map((app, i) => (
            // La freccia si mette solo fra due applicazioni collegate davvero, non fra due rami vicini.
            <li key={app.id} className="dn-hop">
              {i > 0 && app.from === road[i - 1].id && <span aria-hidden="true">↓</span>}
              <Card app={app} />
            </li>
          ))}
        </ol>
      ))}
    </div>
  );
}
