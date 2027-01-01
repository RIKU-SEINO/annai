import { cleanup, fireEvent, render, screen, within } from "@testing-library/preact";
import { afterEach, describe, expect, it } from "vitest";
import type { Action, Answer } from "#/model/action.ts";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";
import { createLayoutController, type LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { App } from "#/ui/app.tsx";
import { cardTitles, messages, problemMessages, statusLabels } from "#/ui/messages.ts";

// fakeController は、state を返し、呼ばれたメソッドを calls に記録する RunController を返す。
function fakeController(initial: RunState) {
  const calls: string[] = [];
  const answers: Answer[] = [];
  const listeners = new Set<() => void>();
  let state = initial;
  const record = (name: string) => async () => {
    calls.push(name);
  };
  const controller: RunController = {
    getState: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    resume: record("resume"),
    start: async (goal) => {
      calls.push(`start:${goal}`);
    },
    proceed: record("proceed"),
    delegate: record("delegate"),
    skip: record("skip"),
    answer: async (answer) => {
      answers.push(answer);
    },
    retry: record("retry"),
    reset: record("reset"),
  };
  const setState = (next: RunState): void => {
    state = next;
    for (const listener of listeners) listener();
  };
  return { controller, calls, answers, setState };
}

// fakeLocator は、どの要素のインデックスにも同じ位置を返す TargetLocator を返す。
function fakeLocator(rect: Rect = { left: 10, top: 20, width: 100, height: 30 }): TargetLocator {
  return { rectOf: () => rect };
}

// layoutController は、何も保存しないストアを使う LayoutController を返す。
function layoutController(): LayoutController {
  return createLayoutController({ load: async () => undefined, save: async () => {} });
}

// showing は、action を表示中の状態を、タイムラインの最後に action を追加して返す。
function showing(action: Action): RunState {
  return { phase: "showing", action, timeline: [{ kind: "action", action, status: "current" }] };
}

// logButtons は、タイムラインの中のボタンのテキストを返す。
function logButtons(): (string | null)[] {
  return within(screen.getByRole("log"))
    .queryAllByRole("button")
    .map((button) => button.textContent);
}

describe("App", () => {
  afterEach(() => cleanup());

  it("idle で目的を入力して開始したとき、start を呼ぶ", () => {
    // Arrange
    const { controller, calls } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.input(screen.getByLabelText(messages.goalLabel), { target: { value: " 送付先を変えたい " } });
    fireEvent.click(screen.getByRole("button", { name: messages.send }));

    // Assert
    expect(calls).toEqual(["start:送付先を変えたい"]);
  });

  it("idle で目的が空のとき、送信ボタンを無効にする", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByRole("button", { name: messages.send })).toHaveProperty("disabled", true);
  });

  it.each<[string, Action, string, string]>([
    ["click の代行", { type: "click", target: 1, label: "ここ", message: "押して" }, messages.delegate, "delegate"],
    ["back の代行", { type: "back", message: "戻って" }, messages.back, "delegate"],
    ["request の完了", { type: "request", message: "選んで" }, messages.done, "proceed"],
    ["click のスキップ", { type: "click", target: 1, label: "ここ", message: "押して" }, messages.skip, "skip"],
  ])("%sのボタンをクリックしたとき、対応するメソッドを呼ぶ", (_name, action, button, method) => {
    // Arrange
    const { controller, calls } = fakeController(showing(action));
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: button }));

    // Assert
    expect(calls).toEqual([method]);
  });

  it("request のとき、代行のボタンを表示しない", () => {
    // Arrange
    const { controller } = fakeController(showing({ type: "request", message: "選んで" }));

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.queryByRole("button", { name: messages.delegate })).toBeNull();
  });

  it("message に HTML が含まれるとき、テキストとして表示する", () => {
    // Arrange
    const message = `<img src=x onerror="alert(1)">押して`;
    const { controller } = fakeController(showing({ type: "request", message }));

    // Act
    const { container } = render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByText(message)).toBeTruthy();
    expect(container.querySelector("img")).toBeNull();
  });

  it("説明を表示したとき、role=log の中に表示し、フォーカスを移動しない", () => {
    // Arrange
    const { controller } = fakeController(showing({ type: "request", message: "選んで" }));
    const before = document.activeElement;

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(within(screen.getByRole("log")).getByText("選んで")).toBeTruthy();
    expect(document.activeElement).toBe(before);
  });

  it("ask の選択肢をクリックしたとき、その選択肢の番号で回答する", () => {
    // Arrange
    const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "個人" }, { label: "法人" }] };
    const { controller, answers } = fakeController(showing(ask));
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: "法人" }));

    // Assert
    expect(answers).toEqual([{ option: 1 }]);
  });

  it("ask に自由記述で回答したとき、その文で回答する", () => {
    // Arrange
    const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "個人" }, { label: "法人" }] };
    const { controller, answers } = fakeController(showing(ask));
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.input(screen.getByLabelText(messages.answerLabel), { target: { value: "わからない" } });
    fireEvent.click(screen.getByRole("button", { name: messages.send }));

    // Assert
    expect(answers).toEqual([{ text: "わからない" }]);
  });

  it.each<[boolean, string[]]>([
    [true, [messages.retry, messages.restart]],
    [false, [messages.restart]],
  ])("failed で再送できるかが %s のとき、表示するボタンが %o になる", (canRetry, buttons) => {
    // Arrange
    const { controller } = fakeController({ phase: "failed", problem: "network", canRetry, timeline: [] });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByText(problemMessages.network)).toBeTruthy();
    expect(logButtons()).toEqual(buttons);
  });

  it.each<[string, RunState, string, string]>([
    [
      "ended で startOver のボタンをクリックした",
      { phase: "ended", action: { type: "finish", message: "終わりました" }, timeline: [] },
      messages.startOver,
      "reset",
    ],
    [
      "failed で retry のボタンをクリックした",
      { phase: "failed", problem: "network", canRetry: true, timeline: [] },
      messages.retry,
      "retry",
    ],
    [
      "failed で restart のボタンをクリックした",
      { phase: "failed", problem: "network", canRetry: true, timeline: [] },
      messages.restart,
      "reset",
    ],
  ])("%sとき、%sを呼ぶ", (_name, state, button, call) => {
    // Arrange
    const { controller, calls } = fakeController(state);
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: button }));

    // Assert
    expect(calls).toEqual([call]);
  });

  it("sending のとき、タイムラインに処理中と表示し、入力欄を無効にする", () => {
    // Arrange
    const { controller } = fakeController({ phase: "sending", timeline: [] });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(within(screen.getByRole("log")).getByText(messages.sending)).toBeTruthy();
    expect(screen.getByLabelText(messages.composerOff)).toHaveProperty("disabled", true);
  });

  it("状態が変わったとき、再描画する", async () => {
    // Arrange
    const { controller, setState } = fakeController({ phase: "sending", timeline: [] });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    const action: Action = { type: "finish", message: "終わりました" };
    setState({ phase: "ended", action, timeline: [{ kind: "action", action, status: "done" }] });

    // Assert
    expect(await screen.findByText("終わりました")).toBeTruthy();
  });

  it("要素のインデックスがある操作を表示しているとき、要素の位置にハイライトの枠と label を表示する", () => {
    // Arrange
    const { controller } = fakeController(
      showing({ type: "click", target: 1, label: "ここを押す", message: "押して" }),
    );

    // Act
    const { container } = render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    const box = container.querySelector<HTMLElement>(".annai-highlight__box");
    expect(box?.style.left).toBe("6px");
    expect(box?.style.top).toBe("16px");
    expect(container.querySelector(".annai-highlight__label")?.textContent).toBe("ここを押す");
  });

  it("要素が見つからないとき、ハイライトの枠を表示しない", () => {
    // Arrange
    const { controller } = fakeController(
      showing({ type: "click", target: 1, label: "ここを押す", message: "押して" }),
    );

    // Act
    const { container } = render(
      <App controller={controller} layout={layoutController()} locator={{ rectOf: () => undefined }} />,
    );

    // Assert
    expect(container.querySelector(".annai-highlight")).toBeNull();
  });

  it("描画中に想定していないエラーが起きたとき、エラーのメッセージを表示する", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    const broken: RunController = {
      ...controller,
      getState: () => {
        throw new Error("broken");
      },
    };

    // Act
    render(<App controller={broken} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByRole("alert").textContent).toContain(messages.unexpected);
  });

  it("折りたたむボタンをクリックしたとき、パネルを非表示にして開くボタンを表示する", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: messages.collapse }));

    // Assert
    expect(screen.queryByRole("region", { name: messages.title })).toBeNull();
    expect(screen.getByRole("button", { name: messages.expand })).toBeTruthy();
  });

  it("折りたたんだ後に開くボタンをクリックしたとき、入力中の目的を保持したままパネルを表示する", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);
    fireEvent.input(screen.getByLabelText(messages.goalLabel), { target: { value: "書きかけ" } });
    fireEvent.click(screen.getByRole("button", { name: messages.collapse }));

    // Act
    fireEvent.click(screen.getByRole("button", { name: messages.expand }));

    // Assert
    expect(screen.getByRole("region", { name: messages.title })).toBeTruthy();
    expect(screen.getByLabelText(messages.goalLabel)).toHaveProperty("value", "書きかけ");
    expect(screen.queryByRole("button", { name: messages.expand })).toBeNull();
  });

  it("外部から toggle したとき、パネルを折りたたむ", async () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    const layout = layoutController();
    render(<App controller={controller} layout={layout} locator={fakeLocator()} />);

    // Act
    layout.toggle();

    // Assert
    expect(await screen.findByRole("button", { name: messages.expand })).toBeTruthy();
  });

  it("目的のある Run のとき、目的をパネルに表示する", () => {
    // Arrange
    const { controller } = fakeController({ phase: "sending", goal: "送付先を変えたい", timeline: [] });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByText("送付先を変えたい")).toBeTruthy();
  });

  it("タイムラインがあるとき、操作の状態と回答を順に表示し、表示中の操作にだけボタンを表示する", () => {
    // Arrange
    const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "個人" }, { label: "法人" }] };
    const skipped: Action = { type: "click", target: 1, label: "「契約」を押す", message: "契約を押して" };
    const current: Action = { type: "click", target: 2, label: "「住所」を押す", message: "住所を押して" };
    const { controller } = fakeController({
      phase: "showing",
      action: current,
      goal: "送付先を変えたい",
      timeline: [
        { kind: "action", action: ask, status: "done" },
        { kind: "answer", text: "法人" },
        { kind: "action", action: skipped, status: "skipped" },
        { kind: "action", action: current, status: "current" },
      ],
    });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    const log = within(screen.getByRole("log"));
    expect(
      log.getAllByText(/送付先を変えたい|どちら？|法人|契約を押して|住所を押して/).map((e) => e.textContent),
    ).toEqual(["送付先を変えたい", "どちら？", "法人", "契約を押して", "住所を押して"]);
    expect([log.getByText(statusLabels.skipped), log.getByText(statusLabels.current)]).toHaveLength(2);
    expect(logButtons()).toEqual([messages.delegate, messages.skip]);
  });

  it.each<[string, Action, string]>([
    [
      "label があるとき",
      { type: "request", target: 3, label: "住所を入力して変更する", message: "入力してください" },
      "住所を入力して変更する",
    ],
    ["request に label がないとき", { type: "request", message: "入力してください" }, cardTitles.request],
  ])("%s、そのテキストを操作の見出しにする", (_name, done, title) => {
    // Arrange
    const current: Action = { type: "finish", message: "終わりました" };
    const { controller } = fakeController({
      phase: "showing",
      action: current,
      goal: "送付先を変えたい",
      timeline: [{ kind: "action", action: done, status: "done" }],
    });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    const log = within(screen.getByRole("log"));
    expect([log.getByText(title), log.getByText(statusLabels.done)]).toHaveLength(2);
  });

  it.each<[string, { shiftKey?: boolean; isComposing?: boolean }, string[]]>([
    ["Enter", {}, ["start:送付先"]],
    ["Shift+Enter", { shiftKey: true }, []],
    ["IME の変換中の Enter", { isComposing: true }, []],
  ])("目的を入力して %s を押したとき、%o を呼ぶ", (_name, init, want) => {
    // Arrange
    const { controller, calls } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);
    const box = screen.getByLabelText(messages.goalLabel);
    fireEvent.input(box, { target: { value: "送付先" } });

    // Act
    fireEvent.keyDown(box, { key: "Enter", ...init });

    // Assert
    expect(calls).toEqual(want);
  });

  it("保存した位置と大きさがあるとき、その位置と大きさでパネルを表示する", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    const layout = layoutController();
    layout.place({ position: { right: 40, bottom: 30 }, size: { width: 400, height: 300 } });

    // Act
    render(<App controller={controller} layout={layout} locator={fakeLocator()} />);

    // Assert
    const panel = screen.getByRole("region", { name: messages.title });
    expect([panel.style.right, panel.style.bottom, panel.style.width, panel.style.height]).toEqual([
      "40px",
      "30px",
      "400px",
      "300px",
    ]);
  });
});
