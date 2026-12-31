// HighlightLabelProps は、HighlightLabel に渡すものを表す。
export type HighlightLabelProps = Readonly<{ text: string; left: number; top: number }>;

// HighlightLabel は、枠の下の位置 left、top に出す短い文言を返す。
export function HighlightLabel({ text, left, top }: HighlightLabelProps) {
  return (
    <div class="annai-highlight__label" style={{ left: `${left}px`, top: `${top}px` }}>
      {text}
    </div>
  );
}
