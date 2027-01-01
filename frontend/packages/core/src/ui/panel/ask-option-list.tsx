import type { Action, Answer } from "#/model/action.ts";

// AskOptionListProps は、AskOptionList の props を表す。
export type AskOptionListProps = Readonly<{
  options: NonNullable<Action["options"]>;
  // onAnswer は、選択された選択肢を回答として受け取る。
  onAnswer: (answer: Answer) => void;
}>;

// AskOptionList は、質問の選択肢を、クリックして回答するボタンのリストとして返す。
export function AskOptionList({ options, onAnswer }: AskOptionListProps) {
  return (
    <ul class="annai-panel__options">
      {options.map((option, index) => (
        <li key={option.label}>
          <button type="button" onClick={() => onAnswer({ option: index })}>
            {option.label}
            {option.description !== undefined && (
              <span class="annai-panel__option-description">{option.description}</span>
            )}
          </button>
        </li>
      ))}
    </ul>
  );
}
