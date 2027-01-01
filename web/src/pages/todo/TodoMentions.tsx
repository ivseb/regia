import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { collab } from "../../api";
import { ElementTitle, ago } from "../../components/ui";
import { useT } from "../../i18n/react";
import { type Todo } from "../../api/todoApi";
import { Describe } from "./Notifications";
import { Card, Section, SECTION_ID, useRefreshTodo } from "./TodoParts";

export function Mentions({ data }: { data: Todo }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const read = useMutation({ mutationFn: (id: string) => collab.markRead(id), onSuccess: refresh });
  return (
    <Section
      id={SECTION_ID.mentions}
      title={t("todo.sec.mentions")}
      count={data.mentions.length}
      hint={t("todo.hint.mentions")}
    >
      {data.mentions.map((n) => {
        const excerpt = typeof n.payload.excerpt === "string" ? n.payload.excerpt : "";
        return (
          <Card key={n.id} label={n.element_key}>
            <div className="flex flex-col gap-0.5">
              <span>
                <Describe n={n} />
              </span>
              {n.title && (
                <span className="text-[12.5px] text-muted">
                  <ElementTitle type={n.type} title={n.title} />
                </span>
              )}
              {excerpt && <span className="min-w-0 text-[12.5px] break-words text-muted">«{excerpt}»</span>}
              <time dateTime={n.created_at} className="text-[12px] text-muted">
                {ago(n.created_at)}
              </time>
            </div>
            <div className="flex flex-wrap gap-2">
              {n.element_key && (
                <Link
                  to="/e/$key"
                  params={{ key: n.element_key }}
                  hash="commenti"
                  onClick={() => read.mutate(n.id)}
                  className="btn btn-primary no-underline"
                >
                  {t("todo.mention.reply")}
                </Link>
              )}
              <button className="btn" disabled={read.isPending} onClick={() => read.mutate(n.id)}>
                {t("todo.mention.done")}
              </button>
            </div>
          </Card>
        );
      })}
    </Section>
  );
}
