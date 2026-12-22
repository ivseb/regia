import { Select } from "../../components/select";
import type { Desk } from "./model";
import { useN } from "./notebook";

/** A quale cosa da capire si riferisce una nota, un incontro o un documento. */
export function TopicSelect({ d, value, change }: { d: Desk; value: string; change: (id: string) => void }) {
  const t = useN();
  if (!d.view.topics.length) return null;
  return (
    <label>
      {t("topic.pick")}
      <Select className="field" value={value} onChange={(ev) => change(ev.target.value)}>
        <option value="">{t("topic.none")}</option>
        {d.view.topics.map((x) => (
          <option key={x.id} value={x.id}>
            {x.title}
          </option>
        ))}
      </Select>
    </label>
  );
}
