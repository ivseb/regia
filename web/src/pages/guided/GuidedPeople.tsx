import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Member } from "../../api";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Draft, Edit } from "./guidedModel";

/** Chi lavora sulla bozza: la apre il titolare, invitando un collega alla volta. */
export function GuidedPeople({
  d,
  owner,
  busy,
  save,
}: {
  d: Draft;
  owner: boolean;
  busy: boolean;
  save: (e: Edit) => void;
}) {
  const t = useT();
  const [typed, write] = useState("");
  const [q, set] = useState("");
  useEffect(() => {
    const id = setTimeout(() => set(typed.trim()), 300);
    return () => clearTimeout(id);
  }, [typed]);
  const people = useQuery({
    queryKey: ["guided-people", d.id, q],
    queryFn: () => call<{ items: Member[] }>("GET", "/members?q=" + encodeURIComponent(q)),
    enabled: owner && q.length >= 2,
    retry: false,
    gcTime: 0,
  });
  const options = people.data?.items
    .filter(
      (m) => !m.service && !d.people.some((p) => p.id === m.id) && ["standard", "requester"].includes(m.member_type),
    )
    .slice(0, 8);
  return (
    <details className="gd-box" data-testid="guide-people">
      <summary>
        {t("ideaGuide.who")} · {d.people.length}
      </summary>
      <p>{t("ideaGuide.collaboration")}</p>
      {d.people.map((p) => (
        <div key={p.id} className="gd-row my-2">
          <strong>{p.name}</strong>
          {owner && p.id !== d.owner && (
            <button
              type="button"
              className="gd-link"
              disabled={busy}
              onClick={() => save({ field: "revoke", text: p.id })}
            >
              {t("ideaGuide.remove", { name: p.name })}
            </button>
          )}
        </div>
      ))}
      {owner && !d.published && !d.portal && (
        <>
          <p>{t("ideaGuide.peopleHelp")}</p>
          <input
            className="field mt-2 w-full"
            aria-label={t("ideaGuide.person")}
            placeholder={t("ideaGuide.person")}
            value={typed}
            onChange={(e) => write(e.target.value)}
          />
          {typed.trim() === q &&
            options?.map((p) => (
              <button
                className="gd-link block"
                type="button"
                key={p.id}
                disabled={busy}
                onClick={() => {
                  save({ field: "invite", text: p.id });
                  write("");
                }}
              >
                {t("ideaGuide.add", { name: p.display_name })}
              </button>
            ))}
          {q && options?.length === 0 && <p>{t("ideaGuide.noPeople")}</p>}
          <ErrorNote error={people.error} />
        </>
      )}
    </details>
  );
}
