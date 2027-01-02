import { Link } from "@tanstack/react-router";
import { useMe } from "../../shell";
import { StalledApprovalsNote, useStalledApprovals } from "../approvals/StalledApprovals";
import { useSetup } from "../setup/SetupStrip";
import { Gruppo, useLargo } from "../../components/tidy";
import { useT } from "../../i18n/react";
import { type Todo } from "../../api/todoApi";
import { OnlyRows } from "./TodoStalled";

/**
 * «Da sapere»: ciò che non è lavoro della persona ma può servire (approvazioni ferme, vulnerabilità senza
 * assegnatario, DevSecOps, rilasci, finestre di seduta, la guida di avvio). Di lato quando c'è spazio; altrimenti in
 * una riga chiudibile sopra l'elenco, così la prima cosa da fare resta in vista.
 */
export function TodoOverview({ data }: { data: Todo }) {
  const t = useT();
  const wide = useLargo();
  const stalled = useStalledApprovals();
  const setup = useSetup(useMe().data);
  const u = data.unowned_vulns;
  const hasRows = (data.quiet_windows ?? 0) > 0 || !!data.releases || !!data.to_decide;
  const n = [stalled > 0, !!u, (data.quiet_windows ?? 0) > 0, !!data.releases, !!data.to_decide, !!setup].filter(
    Boolean,
  ).length;
  if (n === 0) return null;
  const content = (
    <div className="flex flex-col gap-3 text-[13px]">
      <StalledApprovalsNote />
      {u && (
        <p className="m-0" data-testid="vulnerabilita-senza-assegnatario">
          {t("todo.unowned.text", { count: u.open })}
          {u.critical > 0 && (
            <>
              {" "}
              <span className="font-semibold text-danger">{t("todo.unowned.critical", { count: u.critical })}</span>
            </>
          )}{" "}
          <Link to="/devsecops/vulnerabilities" search={{ unowned: true }} className="text-accent underline">
            {t("todo.unowned.link")}
          </Link>
        </p>
      )}
      {hasRows && <OnlyRows data={data} />}
      {setup && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-3" data-testid="avvio-striscia">
          <span>{t("settings.avvio.striscia.testo", { done: setup.done, total: setup.total })}</span>
          <Link to="/settings/setup" className="text-accent underline max-md:py-2">
            {t("settings.avvio.striscia.open")}
          </Link>
          <button type="button" className="touch-44 text-muted underline" onClick={setup.hide}>
            {t("setupGuide.homeStart.doNotShow")}
          </button>
        </p>
      )}
    </div>
  );
  if (wide)
    return (
      <aside aria-labelledby="da-sapere-t" className="flex min-w-0 flex-col gap-2 xl:col-start-2 xl:row-start-1">
        <h2 id="da-sapere-t" className="label m-0 border-b border-hair py-1">
          {t("todo.mustKnow")}
        </h2>
        {content}
      </aside>
    );
  return (
    <Gruppo
      id="da-sapere"
      title={t("todo.mustKnow")}
      count={n}
      recap={
        u && u.critical > 0 ? (
          <span className="font-semibold text-danger">{t("todo.mustKnow.critiche", { count: u.critical })}</span>
        ) : undefined
      }
    >
      {content}
    </Gruppo>
  );
}
