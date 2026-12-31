import { cleanup, fireEvent, render, screen, within } from "@testing-library/preact";
import { afterEach, describe, expect, it } from "vitest";
import type { Action, Answer } from "#/model/action.ts";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";
import { createLayoutController, type LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { RunState } from "#/model/run-state.ts";
import { App } from "#/ui/app.tsx";
import { cardTitles, messages, problemMessages, statusLabels } from "#/ui/messages.ts";

// fakeController は、state を返し、呼ばれたメソッドを calls に残す RunController を返す。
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

// fakeLocator は、どの番号にも同じ位置を返す TargetLocator を返す。
function fakeLocator(rect: Rect = { left: 10, top: 20, width: 100, height: 30 }): TargetLocator {
  return { rectOf: () => rect };
}

// layoutController は、何も保存しない保存先を使う LayoutController を返す。
function layoutController(): LayoutController {
  return createLayoutController({ load: async () => undefined, save: async () => {} });
}

// showing は、action を出している状態を、タイムラインの最後に action を置いて返す。
function showing(action: Action): RunState {
  return { phase: "showing", action, timeline: [{ kind: "action", action, status: "current" }] };
}

// logButtons は、タイムラインの中のボタンの文言を返す。
function logButtons(): (string | null)[] {
  return within(screen.getByRole("log"))
    .queryAllByRole("button")
    .map((button) => button.textContent);
}

describe("App", () => {
  afterEach(() => cleanup());

  it("idle で目的を書いて始めたとき、start を呼ぶ", () => {
    // Arrange
    const { controller, calls } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.input(screen.getByLabelText(messages.goalLabel), { target: { value: " 送付先を変えたい " } });
    fireEvent.click(screen.getByRole("button", { name: messages.send }));

    // Assert
    expect(calls).toEqual(["start:送付先を変えたい"]);
  });

  it("idle で目的が空のとき、始めるボタンを押せない", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByRole("button", { name: messages.send })).toHaveProperty("disabled", true);
  });

  it.each<[string, Action, string, string]>([
    [
      "click で代わりに操作する",
      { type: "click", target: 1, label: "ここ", message: "押して" },
      messages.delegate,
      "delegate",
    ],
    ["back で前の画面に戻る", { type: "back", message: "戻って" }, messages.back, "delegate"],
    ["request で終わった", { type: "request", message: "選んで" }, messages.done, "proceed"],
    ["click で飛ばす", { type: "click", target: 1, label: "ここ", message: "押して" }, messages.skip, "skip"],
  ])("%sを押したとき、メソッドを呼ぶ", (_name, action, button, method) => {
    // Arrange
    const { controller, calls } = fakeController(showing(action));
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: button }));

    // Assert
    expect(calls).toEqual([method]);
  });

  it("request のとき、代わりに操作するボタンを出さない", () => {
    // Arrange
    const { controller } = fakeController(showing({ type: "request", message: "選んで" }));

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.queryByRole("button", { name: messages.delegate })).toBeNull();
  });

  it("message に HTML が入っているとき、文字として出す", () => {
    // Arrange
    const message = `<img src=x onerror="alert(1)">押して`;
    const { controller } = fakeController(showing({ type: "request", message }));

    // Act
    const { container } = render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByText(message)).toBeTruthy();
    expect(container.querySelector("img")).toBeNull();
  });

  it("説明を出したとき、role=log の中に出し、フォーカスを移さない", () => {
    // Arrange
    const { controller } = fakeController(showing({ type: "request", message: "選んで" }));
    const before = document.activeElement;

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(within(screen.getByRole("log")).getByText("選んで")).toBeTruthy();
    expect(document.activeElement).toBe(before);
  });

  it("ask の選択肢を押したとき、その番号で答える", () => {
    // Arrange
    const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "個人" }, { label: "法人" }] };
    const { controller, answers } = fakeController(showing(ask));
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: "法人" }));

    // Assert
    expect(answers).toEqual([{ option: 1 }]);
  });

  it("ask に自由に書いて答えたとき、その文で答える", () => {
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
  ])("failed で送り直せるかが %s のとき、出すボタンが %o になる", (canRetry, buttons) => {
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
      "ended でもう一度始めるを押した",
      { phase: "ended", action: { type: "finish", message: "終わりました" }, timeline: [] },
      messages.startOver,
      "reset",
    ],
    [
      "failed でもう一度送るを押した",
      { phase: "failed", problem: "network", canRetry: true, timeline: [] },
      messages.retry,
      "retry",
    ],
    [
      "failed で始め直すを押した",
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

  it("sending のとき、タイムラインに考えていると出し、入力欄を止める", () => {
    // Arrange
    const { controller } = fakeController({ phase: "sending", timeline: [] });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(within(screen.getByRole("log")).getByText(messages.sending)).toBeTruthy();
    expect(screen.getByLabelText(messages.composerOff)).toHaveProperty("disabled", true);
  });

  it("状態が変わったとき、描き直す", async () => {
    // Arrange
    const { controller, setState } = fakeController({ phase: "sending", timeline: [] });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    const action: Action = { type: "finish", message: "終わりました" };
    setState({ phase: "ended", action, timeline: [{ kind: "action", action, status: "done" }] });

    // Assert
    expect(await screen.findByText("終わりました")).toBeTruthy();
  });

  it("番号のある操作を出しているとき、要素の位置に枠と label を出す", () => {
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

  it("要素が見つからないとき、枠を出さない", () => {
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

  it("描画中に想定していない誤りが起きたとき、うまく動かなかったと出す", () => {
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

  it("畳むボタンを押したとき、パネルを隠して開くボタンを出す", () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Act
    fireEvent.click(screen.getByRole("button", { name: messages.collapse }));

    // Assert
    expect(screen.queryByRole("region", { name: messages.title })).toBeNull();
    expect(screen.getByRole("button", { name: messages.expand })).toBeTruthy();
  });

  it("畳んだ後に開くボタンを押したとき、書きかけの目的を残したままパネルを出す", () => {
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

  it("外から toggle したとき、パネルを畳む", async () => {
    // Arrange
    const { controller } = fakeController({ phase: "idle" });
    const layout = layoutController();
    render(<App controller={controller} layout={layout} locator={fakeLocator()} />);

    // Act
    layout.toggle();

    // Assert
    expect(await screen.findByRole("button", { name: messages.expand })).toBeTruthy();
  });

  it("目的のある Run のとき、目的をパネルに出す", () => {
    // Arrange
    const { controller } = fakeController({ phase: "sending", goal: "送付先を変えたい", timeline: [] });

    // Act
    render(<App controller={controller} layout={layoutController()} locator={fakeLocator()} />);

    // Assert
    expect(screen.getByText("送付先を変えたい")).toBeTruthy();
  });

  it("タイムラインがあるとき、操作の進み具合と答えを順に出し、いま示している操作にだけボタンを出す", () => {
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
  ])("%s、その文言を操作の見出しにする", (_name, done, title) => {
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
    ["変換中の Enter", { isComposing: true }, []],
  ])("目的を書いて %s を押したとき、%o を呼ぶ", (_name, init, want) => {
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

  it("保存した位置と大きさがあるとき、その位置と大きさでパネルを出す", () => {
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
