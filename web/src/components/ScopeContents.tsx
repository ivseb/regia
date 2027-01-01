import { Link } from "@tanstack/react-router";
import { pathOn } from "../modules";
import { useMe } from "../shell";
import { tr as t } from "../i18n/core";
import { type ReleaseDetail } from "../api/releasesApi";

export function ScopeContents({ d }: { d: ReleaseDetail }) {
  const me = useMe();
  const planned = d.items.filter((i) => d.plan?.status === "planned" || i.manual?.planned);
  const included = d.items.filter((i) => i.proof === "manifest" || i.proof === "attested");
  const excluded = [
    ...new Set([
      ...d.items.filter((i) => i.proof === "absent").map((i) => i.key),
      ...(d.removed ?? []).filter((i) => !d.items.some((item) => item.key === i.key)).map((i) => i.key),
    ]),
  ];
  return (
    <div className="flex min-w-0 flex-col gap-2 text-sm [overflow-wrap:anywhere]">
      {!d.items.length && (
        <p className="m-0 text-muted">{t(d.hidden ? "releases.desk.hidden" : "releases.desk.empty")}</p>
      )}
      {(!!d.items.length || !!excluded.length) && (
        <div className="grid gap-3 sm:grid-cols-3">
          {(
            [
              ["releases.desk.planned", planned.map((i) => i.key)],
              ["releases.desk.included", included.map((i) => i.key)],
              ["releases.desk.excluded", excluded],
            ] as const
          ).map(([label, keys]) => (
            <div key={label}>
              <b>
                {t(label)} · {keys.length}
              </b>
              <div className="flex flex-wrap gap-2">
                {keys.map((key) => (
                  <Link key={key} to="/e/$key" params={{ key }}>
                    {key}
                  </Link>
                ))}
              </div>
            </div>
          ))}
        </div>
      )}
      {!!d.dependencies?.length && (
        <div>
          <b>{t("releases.desk.dependencies")}</b>
          {d.dependencies.map((x) => (
            <div key={x.source + x.key}>
              {x.source} →{" "}
              <Link to="/e/$key" params={{ key: x.key }}>
                {x.key}
              </Link>{" "}
              · <span className={x.done ? "text-ok" : "text-flag"}>{x.state}</span>
            </div>
          ))}
        </div>
      )}
      {d.conflicts?.map((c, i) => (
        <p key={i} className="m-0 text-flag">
          {c.message}
        </p>
      ))}
      {pathOn(me.data, "/change/cab") && d.plan?.change?.element_key && (
        <Link to="/change/cab/dossier/$ref" params={{ ref: d.plan.change.element_key }}>
          {t("releases.desk.file")} · {d.plan.change.number}
        </Link>
      )}
    </div>
  );
}
