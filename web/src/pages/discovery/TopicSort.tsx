import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

export function TopicSort({ d }: { d: Desk }) {
  const t = useN();
  const save = useSaveEntry(d);
  const topics = [...d.view.topics].sort((a, b) => a.position - b.position);
  function move(from: number, to: number) {
    const order = topics.map((x) => x.id);
    [order[from], order[to]] = [order[to], order[from]];
    save.mutate({ action: "topic_order", notebook: { order } });
  }
  return (
    <div>
      {topics.map((x, i) => (
        <div key={x.id} className="dn-do">
          <strong>{x.title}</strong>
          <div className="ds-flex">
            <button
              type="button"
              className="btn"
              disabled={!i || save.busy}
              aria-label={t("topics.up", { title: x.title })}
              onClick={() => move(i, i - 1)}
            >
              ↑
            </button>
            <button
              type="button"
              className="btn"
              disabled={i === topics.length - 1 || save.busy}
              aria-label={t("topics.down", { title: x.title })}
              onClick={() => move(i, i + 1)}
            >
              ↓
            </button>
          </div>
        </div>
      ))}
      <SaveError error={save.error} />
    </div>
  );
}
