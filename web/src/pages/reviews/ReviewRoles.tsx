// Chi compila un questionario: i ruoli dell'organizzazione sugli elementi, in ordine di preferenza.
import { useQuery } from "@tanstack/react-query";
import { projectsApi } from "../../api/projectsApi";
import { Select } from "../../components/select";
import { ROLE_NAMES } from "../../components/ui";
import { useT } from "../../i18n/react";

/** I ruoli che si possono avere su un elemento, compresi quelli creati dall'organizzazione. */
export function useObjectRoles() {
  const q = useQuery({ queryKey: ["project-settings"], queryFn: projectsApi.settings, staleTime: 60_000 });
  // Due ruoli con lo stesso nome si distinguono con la chiave.
  const roles = (q.data?.available_roles ?? []).map((r, _i, all) =>
    all.some((x) => x.key !== r.key && x.name === r.name) ? { ...r, name: `${r.name} (${r.key})` } : r,
  );
  return { roles, nameOf: (key: string) => roles.find((r) => r.key === key)?.name ?? ROLE_NAMES[key] ?? key };
}

/** Ruoli che compilano, in ordine di preferenza: un menu per riga, con su e giù. */
export function RoleRows({ rows, onChange }: { rows: string[]; onChange: (r: string[]) => void }) {
  const t = useT();
  const { roles } = useObjectRoles();
  const move = (i: number, d: -1 | 1) => {
    const j = i + d;
    if (j < 0 || j >= rows.length) return;
    const c = [...rows];
    [c[i], c[j]] = [c[j], c[i]];
    onChange(c);
  };
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1.5 border-0 p-0 sm:col-span-2">
      <legend className="label mb-1 p-0">{t("settings.review.rolesThatFillIn")}</legend>
      {rows.length === 0 && <p className="m-0 text-[12.5px] text-muted">{t("configHub.review.rolesDefault")}</p>}
      <ul className="m-0 flex list-none flex-col gap-1.5 p-0" data-testid="ruoli-compilano">
        {rows.map((r, i) => (
          <li key={i} className="flex flex-wrap items-center gap-2">
            <span className="w-5 text-right font-mono text-[12px] text-muted">{i + 1}</span>
            <Select
              className="field w-auto min-w-48"
              aria-label={t("configHub.review.roleN", { n: i + 1 })}
              value={r}
              onChange={(e) => onChange(rows.map((x, j) => (j === i ? e.target.value : x)))}
            >
              {!roles.some((x) => x.key === r) && <option value={r}>{r && (ROLE_NAMES[r] ?? r)}</option>}
              {roles.map((x) => (
                <option key={x.key} value={x.key}>
                  {x.name}
                </option>
              ))}
            </Select>
            <button
              type="button"
              className="btn px-2 py-0.5"
              disabled={i === 0}
              aria-label={t("configHub.review.roleUp", { n: i + 1 })}
              onClick={() => move(i, -1)}
            >
              ↑
            </button>
            <button
              type="button"
              className="btn px-2 py-0.5"
              disabled={i === rows.length - 1}
              aria-label={t("configHub.review.roleDown", { n: i + 1 })}
              onClick={() => move(i, 1)}
            >
              ↓
            </button>
            <button
              type="button"
              className="text-[12px] text-muted underline hover:text-danger"
              onClick={() => onChange(rows.filter((_, j) => j !== i))}
            >
              {t("settings.common.drop")}
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent hover:underline"
        onClick={() => onChange([...rows, ""])}
      >
        {t("configHub.review.addRole")}
      </button>
    </fieldset>
  );
}
