import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Lookup, ReachLink } from "../../api/discoveryAssistantApi";
import { eaApi } from "../../api/eaApi";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { useR } from "./reach";
import { SaveError } from "./SaveError";

/** Il collegamento si sceglie come frase intera: chi chiama chi si legge, non si deduce. */
function LinkForm({ d, lookup, link, app, close }: LinkProps & { close: () => void }) {
  const t = useR();
  const tr = useN();
  const save = useSaveEntry(d);
  const types = useQuery({ queryKey: ["ea", "relation-types"], queryFn: () => eaApi.relationTypes() });
  const [choice, choose] = useState("");
  const fits = (list: string[] | null) => !list?.length || list.includes("application");
  const usable = (types.data?.items ?? []).filter(
    (x) => x.category === "dependency" && !x.archived && fits(x.source_types) && fits(x.target_types),
  );
  const pick = (reverse: boolean) =>
    usable.map((x) => (
      <option key={x.key} value={(reverse ? "<" : ">") + x.key}>
        {reverse ? `${link.with} ${x.outward_name} ${app}` : `${app} ${x.outward_name} ${link.with}`}
      </option>
    ));
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const body = { app: link.app, target: link.target, type: choice.slice(1), reverse: choice.startsWith("<") };
        save.mutate({ action: "reach_link", id: lookup.id, link: body }, { onSuccess: close });
      }}
    >
      <label>
        {t("linkHow")}
        <Select className="field" value={choice} onChange={(ev) => choose(ev.target.value)}>
          <option value="">{t("linkChoose")}</option>
          {pick(false)}
          {pick(true)}
        </Select>
      </label>
      <ErrorNote error={types.error} />
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={!choice || save.busy}>
          {t("linkAdd")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}

type LinkProps = { d: Desk; lookup: Lookup; link: ReachLink; app: string };

function Missing(p: LinkProps) {
  const { d, link, app } = p;
  const t = useR();
  const me = useMe().data;
  const [open, show] = useState(false);
  const perms = me?.active_tenant?.permissions ?? [];
  const can = d.edit && moduleOn(me, "architecture") && (perms.includes("*") || perms.includes("architecture.write"));
  const name = t("link", { app, with: link.with });
  return (
    <li className="dn-item ds-stack dn-tight" data-testid="reach-link">
      <strong>{name}</strong>
      <p>{link.how}</p>
      {link.added ? (
        <span className="ds-ok ds-fit">{t("linkAdded")}</span>
      ) : !link.target ? (
        <small>{t("linkUnknown")}</small>
      ) : !can ? (
        <small>{t("linkAsk")}</small>
      ) : open ? (
        <LinkForm {...p} close={() => show(false)} />
      ) : (
        <button type="button" className="btn ds-fit" aria-label={t("linkAdd") + ": " + name} onClick={() => show(true)}>
          {t("linkAdd")}
        </button>
      )}
    </li>
  );
}

/** I collegamenti visti nel codice che in Architettura non ci sono: Regia li mostra, li aggiunge una persona. */
export function ReachLinks({ d, lookup }: { d: Desk; lookup: Lookup }) {
  const t = useR();
  const { apps, links } = lookup.result.reach!;
  if (!links.length) return null;
  return (
    <section className="ds-focus ds-stack">
      <h2>{t("links")}</h2>
      <p>{t("linksHint")}</p>
      <ul className="dn-found ds-stack">
        {links.map((x) => (
          <Missing
            key={x.app + x.with}
            d={d}
            lookup={lookup}
            link={x}
            app={apps.find((a) => a.id === x.app)?.name ?? ""}
          />
        ))}
      </ul>
      {links.some((x) => x.added) && <p role="status">{t("linkAgain")}</p>}
    </section>
  );
}
