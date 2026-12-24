// Il giudizio sui collegamenti dentro «Prepara le vulnerabilità»: lo dà il server ed è lo stesso di «Collegamenti»,
// con la stessa frase. I passi della pagina sono aggiunte e qui non contano.
import { Link } from "@tanstack/react-router";
import type { PrepApp, PrepView } from "../../api/prepareApi";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { TONE } from "../../lib/connections";
import { pathVisible } from "../../modules";
import { useMe } from "../../shell";
import { Reasons } from "../connections/Reasons";

const TO_FIX = ["stopped", "part", "never"] as const;

export function PrepareSummary({ v }: { v: PrepView }) {
  const t = useT();
  const links = pathVisible(useMe().data, "/settings/links");
  const s = v.summary;
  return (
    <section className="flex flex-col gap-2" aria-label={t("prepare.data")} data-testid="prepara-riepilogo">
      <SectionTitle>{t("prepare.data")}</SectionTitle>
      <p className="m-0 text-[17px]">
        {s.applications === 0
          ? t("connections.none")
          : t("connections.summary", { count: s.receiving, total: s.applications })}
      </p>
      {s.receiving < s.applications && (
        <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1 p-0">
          {TO_FIX.filter((k) => s[k] > 0).map((k) => {
            const text = `${s[k]} ${t(`connections.g.${k}`, { count: s[k] })}`;
            return (
              <li key={k}>
                {links ? (
                  <Link to="/settings/links" search={{ state: k }} className="text-accent underline">
                    {text}
                  </Link>
                ) : (
                  text
                )}
              </li>
            );
          })}
        </ul>
      )}
      {s.silent > 0 && <p className="m-0 text-muted">{t("prepare.silent", { count: s.silent })}</p>}
      {v.truncated && <p className="m-0 text-flag">{t("prepare.truncated", { max: v.items.length })}</p>}
    </section>
  );
}

/** Lo stato di un'applicazione, che cosa manca e, per chi può, la guida che la collega. */
export function PrepareVerdict({ app }: { app: PrepApp }) {
  const t = useT();
  const links = pathVisible(useMe().data, "/settings/links");
  return (
    <div className="flex flex-col items-start gap-1" data-testid="prepara-giudizio" data-state={app.state}>
      <strong className={TONE[app.state]}>{t(`connections.state.${app.state}`)}</strong>
      {app.state !== "supplier" && <Reasons why={app.why} named={app.services.length > 1} />}
      {links && app.can_connect && app.why.length > 0 && app.state !== "supplier" && (
        <Link to="/settings/links" search={{ app: app.application_key }} className="btn mt-1 no-underline">
          {t(app.state === "never" ? "connections.connectThis" : "connections.go.open")}
        </Link>
      )}
    </div>
  );
}
