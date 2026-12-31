import type { Action, Answer } from "#/model/action.ts";

// AskOptionListProps は、AskOptionList に渡すものを表す。
export type AskOptionListProps = Readonly<{
  options: NonNullable<Action["options"]>;
  // onAnswer は、選ばれた選択肢を答えとして受け取る。
  onAnswer: (answer: Answer) => void;
}>;

// AskOptionList は、質問の選択肢を、押して答えるボタンの並びとして返す。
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
