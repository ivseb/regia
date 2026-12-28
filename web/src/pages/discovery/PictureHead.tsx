import type { Desk } from "./model";
import { useP } from "./picture";

/** Le tre righe da leggere per prime. Un quadro scritto prima che esistessero ha ancora il suo riassunto. */
export function PictureHead({ d }: { d: Desk }) {
  const t = useP();
  const { picture: p } = d.view;
  const rows = [
    [t("brief"), p.brief],
    [t("problem"), p.problem],
    [t("request"), p.asked],
    [t("blocks"), p.blocks],
  ].filter(([, text]) => text);
  if (!rows.length && !p.changes.length) return null;
  return (
    <dl className="dn-lines">
      {rows.map(([name, text]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd>{text}</dd>
        </div>
      ))}
      {!!p.changes.length && (
        <div className="dn-changed">
          <dt>{t("changes")}</dt>
          <dd>{p.changes.join(" ")}</dd>
        </div>
      )}
    </dl>
  );
}
