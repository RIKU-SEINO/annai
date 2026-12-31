import type { TargetLocator } from "#/model/page-reader.ts";
import highlightCss from "#/ui/highlight/highlight.css?inline";
import { HighlightLabel } from "#/ui/highlight/highlight-label.tsx";
import { useElementRect } from "#/ui/highlight/use-element-rect.ts";

// HighlightProps は、Highlight に渡すものを表す。
export type HighlightProps = Readonly<{ locator: TargetLocator; target: number; label: string | undefined }>;

// padding は、枠を要素からどれだけ離すかを px で表す。
const padding = 4;

// labelGap は、枠と label の間をどれだけ空けるかを px で表す。
const labelGap = 6;

// Highlight は、番号 target の要素を囲む枠と、その下の label を返す。要素が見つからなければ何も返さない。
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
