import { useRef } from "preact/hooks";
import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { messages } from "#/ui/messages.ts";
import { ActionEntry } from "#/ui/panel/action-entry.tsx";
import { AnnaiMessage } from "#/ui/panel/annai-message.tsx";
import { TimelineTail } from "#/ui/panel/timeline-tail.tsx";
import { useAutoScroll } from "#/ui/panel/use-auto-scroll.ts";
import { UserBubble } from "#/ui/panel/user-bubble.tsx";

// ChatTimelineProps は、ChatTimeline の props を表す。
export type ChatTimelineProps = Readonly<{ state: RunState; controller: RunController }>;

// ChatTimeline は、目的、annai が表示した操作、利用者の回答を、古い順に並べたタイムラインを返す。
export function ChatTimeline({ state, controller }: ChatTimelineProps) {
  const list = useRef<HTMLDivElement>(null);
  const onScroll = useAutoScroll(list, state);
  const accepting = state.phase === "operating" || state.phase === "showing";
  return (
    <div ref={list} class="annai-chat__log" role="log" aria-label={messages.timeline} onScroll={onScroll}>
      {state.phase === "idle" ? (
        <p class="annai-chat__welcome">{messages.welcome}</p>
      ) : (
        state.timeline.map((entry, index) => {
          switch (entry.kind) {
            case "goal":
            case "answer":
              return <UserBubble key={index} text={entry.text} />;
            case "stopped":
              return <AnnaiMessage key={index} text={messages.stopped} />;
            case "action":
              return (
                <ActionEntry
                  key={index}
                  action={entry.action}
                  status={entry.status}
                  active={accepting && entry.status === "current"}
                  operating={state.phase === "operating"}
                  confirm={entry.confirm === true}
                  controller={controller}
                />
              );
            default: {
              const unhandled: never = entry;
              return unhandled;
            }
          }
        })
      )}
      <TimelineTail state={state} controller={controller} />
    </div>
  );
}
