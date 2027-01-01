import type { TargetLocator } from "#/model/page-reader.ts";
import highlightCss from "#/ui/highlight/highlight.css?inline";
import { HighlightLabel } from "#/ui/highlight/highlight-label.tsx";
import { useElementRect } from "#/ui/highlight/use-element-rect.ts";

// HighlightProps は、Highlight の props を表す。
export type HighlightProps = Readonly<{ locator: TargetLocator; target: number; label: string | undefined }>;

// padding は、要素とハイライトの枠の間隔を px で表す。
const padding = 4;

// labelGap は、ハイライトの枠と label の間隔を px で表す。
const labelGap = 6;

// Highlight は、要素のインデックス target の要素を囲む枠と、その下の label を返す。
export function Highlight({ locator, target, label }: HighlightProps) {
  const rect = useElementRect(locator, target);
  if (rect === undefined) return null;
  const box = {
    left: rect.left - padding,
    top: rect.top - padding,
    width: rect.width + padding * 2,
    height: rect.height + padding * 2,
  };
  return (
    <div class="annai-highlight" aria-hidden="true">
      <style>{highlightCss}</style>
      <div
        class="annai-highlight__box"
        style={{ left: `${box.left}px`, top: `${box.top}px`, width: `${box.width}px`, height: `${box.height}px` }}
      />
      {label !== undefined && <HighlightLabel text={label} left={box.left} top={box.top + box.height + labelGap} />}
    </div>
  );
}
