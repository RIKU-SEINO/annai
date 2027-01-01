import type { TargetLocator } from "#/model/page-reader.ts";
import highlightCss from "#/ui/highlight/highlight.css?inline";
import { useTargetRects } from "#/ui/highlight/use-element-rect.ts";

// HighlightProps は、Highlight の props を表す。
export type HighlightProps = Readonly<{ locator: TargetLocator; targets: readonly number[] }>;

// padding は、要素とハイライトの枠の間隔を px で表す。
const padding = 4;

// Highlight は、要素のインデックス targets の要素を、近いものどうしでまとめて囲む枠を返す。
export function Highlight({ locator, targets }: HighlightProps) {
  const rects = useTargetRects(locator, targets);
  if (rects.length === 0) return null;
  return (
    <div class="annai-highlight" aria-hidden="true">
      <style>{highlightCss}</style>
      {rects.map((rect) => (
        <div
          key={`${rect.left},${rect.top}`}
          class="annai-highlight__box"
          style={{
            left: `${rect.left - padding}px`,
            top: `${rect.top - padding}px`,
            width: `${rect.width + padding * 2}px`,
            height: `${rect.height + padding * 2}px`,
          }}
        />
      ))}
    </div>
  );
}
