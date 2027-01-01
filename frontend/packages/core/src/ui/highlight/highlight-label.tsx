// HighlightLabelProps は、HighlightLabel の props を表す。
export type HighlightLabelProps = Readonly<{ text: string; left: number; top: number }>;

// HighlightLabel は、ハイライトの枠の下の位置 left、top に表示する label を返す。
export function HighlightLabel({ text, left, top }: HighlightLabelProps) {
  return (
    <div class="annai-highlight__label" style={{ left: `${left}px`, top: `${top}px` }}>
      {text}
    </div>
  );
}
