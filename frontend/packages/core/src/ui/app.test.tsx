import { cleanup, fireEvent, render, screen, within } from "@testing-library/preact";
import { afterEach, describe, expect, it } from "vitest";
import type { Action, Answer } from "#/model/action.ts";
import type { Rect, TargetLocator } from "#/model/page-reader.ts";
import { createLayoutController, type LayoutController } from "#/model/panel-layout.ts";
import type { RunController } from "#/model/run-controller.ts";
import type { Cursor, RunState } from "#/model/run-state.ts";
import type { CardStatus } from "#/model/timeline.ts";
import { App } from "#/ui/app.tsx";
import { cardTitles, messages, problemMessages, statusLabels, statusSymbols } from "#/ui/messages.ts";

// fakeController は、state を返し、呼ばれたメソッドを calls に、回答を answers に記録する RunController を返す。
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
    sendGoal: async (goal) => {
      calls.push(`sendGoal:${goal}`);
    },
    complete: record("complete"),
    approve: record("approve"),
    deny: record("deny"),
    skip: record("skip"),
    answer: async (answer) => {
      answers.push(answer);
    },
    cancel: record("cancel"),
    stop: record("stop"),
    retry: record("retry"),
    reset: record("reset"),
  };
  const setState = (next: RunState): void => {
    state = next;
    for (const listener of listeners) listener();
  };
  return { controller, calls, answers, setState };
}

// defaultRect は、fakeLocator が返す要素の位置を表す。
const defaultRect: Rect = { left: 10, top: 20, width: 100, height: 30 };

// fakeLocator は、どの要素のインデックスにも同じ位置 rect を返す TargetLocator を返す。
function fakeLocator(rect: Rect = defaultRect): TargetLocator {
  return { rectOf: () => rect };
}

// mapLocator は、要素のインデックスごとに rects の位置を返し、rects にないインデックスには undefined を返す TargetLocator を返す。
function mapLocator(rects: Readonly<Record<number, Rect>>): TargetLocator {
  return { rectOf: (target) => rects[target] };
}

// layoutController は、何も保存しないストアを使う LayoutController を返す。
function layoutController(): LayoutController {
  return createLayoutController({ load: async () => undefined, save: async () => {} });
}

// renderApp は、controller と locator を渡した App を描画し、描画した結果を返す。
function renderApp(controller: RunController, locator: TargetLocator = fakeLocator()) {
  return render(<App controller={controller} layout={layoutController()} locator={locator} />);
}

// clickOperate は、要素のインデックス target の要素をクリックする operate を返す。
function clickOperate(target: number): Action {
  return { type: "operate", operation: { kind: "click", target }, label: "「住所」を押す", message: "住所を押します" };
}

// showing は、action を表示中の状態を、タイムラインの最後に action を追加して返す。
function showing(action: Action, confirm = false): RunState {
  return {
    phase: "showing",
    action,
    confirm,
    timeline: [{ kind: "action", action, status: "current", ...(confirm ? { confirm: true } : {}) }],
  };
}

// operating は、annai が action を実行する前の状態を、タイムラインの最後に action を追加し、annai のカーソルを cursor にして返す。
function operating(action: Action, cursor?: Cursor): RunState {
  return {
    phase: "operating",
    action,
    timeline: [{ kind: "action", action, status: "current" }],
    ...(cursor === undefined ? {} : { cursor }),
  };
}

// logButtons は、タイムラインの中のボタンのテキストを返す。
function logButtons(): (string | null)[] {
  return within(screen.getByRole("log"))
    .queryAllByRole("button")
    .map((button) => button.textContent);
}

// highlightBoxes は、描画したハイライトの枠の要素を返す。
function highlightBoxes(container: ParentNode): HTMLElement[] {
  return [...container.querySelectorAll<HTMLElement>(".annai-highlight__box")];
}

const ask: Action = { type: "ask", message: "どちら？", options: [{ label: "個人" }, { label: "法人" }] };
const request: Action = { type: "request", targets: [1], label: "住所を入力する", message: "住所を入力してください" };
const finish: Action = { type: "finish", message: "終わりました", outcome: "achieved" };

describe("App", () => {
  afterEach(() => cleanup());

  describe("idle", () => {
    it("idle のとき、タイムラインに案内の文を表示する", () => {
      // Arrange
      const { controller } = fakeController({ phase: "idle" });

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(messages.welcome)).toBeTruthy();
    });

    it("idle で目的を入力して送信したとき、前後の空白を除いた目的で sendGoal を呼ぶ", () => {
      // Arrange
      const { controller, calls } = fakeController({ phase: "idle" });
      renderApp(controller);

      // Act
      fireEvent.input(screen.getByLabelText(messages.goalLabel), { target: { value: " 送付先を変えたい " } });
      fireEvent.click(screen.getByRole("button", { name: messages.send }));

      // Assert
      expect(calls).toEqual(["sendGoal:送付先を変えたい"]);
    });

    it("idle で目的が空のとき、送信ボタンを無効にする", () => {
      // Arrange
      const { controller } = fakeController({ phase: "idle" });

      // Act
      renderApp(controller);

      // Assert
      expect(screen.getByRole("button", { name: messages.send })).toHaveProperty("disabled", true);
    });

    it.each<[string, { shiftKey?: boolean; isComposing?: boolean }, string[]]>([
      ["Enter", {}, ["sendGoal:送付先"]],
      ["Shift+Enter", { shiftKey: true }, []],
      ["IME の変換中の Enter", { isComposing: true }, []],
    ])("目的を入力して %s を押したとき、%o を呼ぶ", (_name, init, want) => {
      // Arrange
      const { controller, calls } = fakeController({ phase: "idle" });
      renderApp(controller);
      const box = screen.getByLabelText(messages.goalLabel);
      fireEvent.input(box, { target: { value: "送付先" } });

      // Act
      fireEvent.keyDown(box, { key: "Enter", ...init });

      // Assert
      expect(calls).toEqual(want);
    });
  });

  describe("sending", () => {
    it("sending のとき、タイムラインに「考えています」と表示し、入力欄を無効にする", () => {
      // Arrange
      const { controller } = fakeController({ phase: "sending", timeline: [] });

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(messages.sending)).toBeTruthy();
      expect(screen.getByLabelText(messages.composerOff)).toHaveProperty("disabled", true);
    });

    it("sending のとき、送信ボタンの代わりに停止ボタンを表示する", () => {
      // Arrange
      const { controller } = fakeController({ phase: "sending", timeline: [] });

      // Act
      renderApp(controller);

      // Assert
      expect(screen.getByRole("button", { name: messages.stop })).toHaveProperty("disabled", false);
      expect(screen.queryByRole("button", { name: messages.send })).toBeNull();
    });

    it("sending で停止ボタンをクリックしたとき、stop を呼ぶ", () => {
      // Arrange
      const { controller, calls } = fakeController({ phase: "sending", timeline: [] });
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: messages.stop }));

      // Assert
      expect(calls).toEqual(["stop"]);
    });
  });

  describe("operating", () => {
    it("operating のとき、操作の行と「この操作を中止」のみをボタンとして表示し、入力欄を無効にする", () => {
      // Arrange
      const { controller } = fakeController(operating(clickOperate(1)));

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText("「住所」を押す")).toBeTruthy();
      expect(logButtons()).toEqual([messages.cancel]);
      expect(screen.getByLabelText(messages.composerOff)).toHaveProperty("disabled", true);
    });

    it("operating で「この操作を中止」をクリックしたとき、cancel を呼ぶ", () => {
      // Arrange
      const { controller, calls } = fakeController(operating(clickOperate(1)));
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: messages.cancel }));

      // Assert
      expect(calls).toEqual(["cancel"]);
    });

    it("operating のとき、ハイライトの枠を表示しない", () => {
      // Arrange
      const { controller } = fakeController(operating(clickOperate(1)));

      // Act
      const { container } = renderApp(controller);

      // Assert
      expect(highlightBoxes(container)).toEqual([]);
    });
  });

  describe("request", () => {
    it("request を表示しているとき、「完了」と「この操作をスキップ」をボタンとして表示する", () => {
      // Arrange
      const { controller } = fakeController(showing(request));

      // Act
      renderApp(controller);

      // Assert
      expect(logButtons()).toEqual([messages.done, messages.skipOperation]);
    });

    it.each<[string, string]>([
      [messages.done, "complete"],
      [messages.skipOperation, "skip"],
    ])("request で「%s」をクリックしたとき、%s を呼ぶ", (button, method) => {
      // Arrange
      const { controller, calls } = fakeController(showing(request));
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: button }));

      // Assert
      expect(calls).toEqual([method]);
    });

    it("request の targets の要素が近いとき、画面にある要素をすべて含む1つの枠を表示する", () => {
      // Arrange
      const action: Action = { type: "request", targets: [1, 2, 3], message: "入力してください" };
      const { controller } = fakeController(showing(action));
      const locator = mapLocator({
        1: { left: 10, top: 20, width: 100, height: 30 },
        2: { left: 50, top: 60, width: 40, height: 80 },
      });

      // Act
      const { container } = renderApp(controller, locator);

      // Assert
      const boxes = highlightBoxes(container);
      expect(boxes).toHaveLength(1);
      const box = boxes[0];
      expect([box?.style.left, box?.style.top, box?.style.width, box?.style.height]).toEqual([
        "6px",
        "16px",
        "108px",
        "128px",
      ]);
    });

    it("request の targets の要素が離れているとき、要素ごとに枠を表示する", () => {
      // Arrange
      const action: Action = { type: "request", targets: [1, 2], message: "変更するものを押してください" };
      const { controller } = fakeController(showing(action));
      const locator = mapLocator({
        1: { left: 10, top: 20, width: 40, height: 20 },
        2: { left: 500, top: 400, width: 40, height: 20 },
      });

      // Act
      const { container } = renderApp(controller, locator);

      // Assert
      const boxes = highlightBoxes(container).map((box) => [box.style.left, box.style.top]);
      expect(boxes).toEqual([
        ["6px", "16px"],
        ["496px", "396px"],
      ]);
    });

    it("request の targets の要素が画面に1つもないとき、ハイライトの枠を表示しない", () => {
      // Arrange
      const { controller } = fakeController(showing(request));

      // Act
      const { container } = renderApp(controller, mapLocator({}));

      // Assert
      expect(container.querySelector(".annai-highlight")).toBeNull();
    });

    it("request に targets がないとき、ハイライトの枠を表示しない", () => {
      // Arrange
      const { controller } = fakeController(showing({ type: "request", message: "選んでください" }));

      // Act
      const { container } = renderApp(controller);

      // Assert
      expect(container.querySelector(".annai-highlight")).toBeNull();
    });

    it("request に label がないとき、request の文言を操作の見出しにする", () => {
      // Arrange
      const { controller } = fakeController(showing({ type: "request", message: "選んでください" }));

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(cardTitles.request)).toBeTruthy();
    });

    it("message に HTML が含まれるとき、テキストとして表示する", () => {
      // Arrange
      const message = `<img src=x onerror="alert(1)">押して`;
      const { controller } = fakeController(showing({ type: "request", message }));

      // Act
      const { container } = renderApp(controller);

      // Assert
      expect(screen.getByText(message)).toBeTruthy();
      expect(container.querySelector("img")).toBeNull();
    });

    it("説明を表示したとき、role=log の中に表示し、フォーカスを移動しない", () => {
      // Arrange
      const { controller } = fakeController(showing(request));
      const before = document.activeElement;

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(request.message)).toBeTruthy();
      expect(document.activeElement).toBe(before);
    });
  });

  describe("confirm", () => {
    it("confirm の operate を表示しているとき、元に戻せない旨と「許可する」「拒否する」を表示する", () => {
      // Arrange
      const { controller } = fakeController(showing(clickOperate(1), true));

      // Act
      renderApp(controller);

      // Assert
      const log = within(screen.getByRole("log"));
      expect(log.getByText(messages.irreversible)).toBeTruthy();
      expect(logButtons()).toEqual([messages.approve, messages.deny]);
    });

    it.each([
      [messages.approve, "approve"],
      [messages.deny, "deny"],
    ])("confirm の operate で「%s」を押したとき、%s を呼ぶ", (button, method) => {
      // Arrange
      const { controller, calls } = fakeController(showing(clickOperate(1), true));
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: button }));

      // Assert
      expect(calls).toEqual([method]);
    });

    it("confirm の operate を表示しているとき、operate の要素の位置にハイライトの枠を表示する", () => {
      // Arrange
      const { controller } = fakeController(showing(clickOperate(1), true));

      // Act
      const { container } = renderApp(controller);

      // Assert
      const box = highlightBoxes(container)[0];
      expect([box?.style.left, box?.style.top]).toEqual(["6px", "16px"]);
    });

    it("confirm ではない request を表示しているとき、元に戻せない旨を表示しない", () => {
      // Arrange
      const { controller } = fakeController(showing(request));

      // Act
      renderApp(controller);

      // Assert
      expect(screen.queryByText(messages.irreversible)).toBeNull();
    });
  });

  describe("ask", () => {
    it("ask を表示しているとき、選択肢と「この質問をスキップ」をボタンとして表示する", () => {
      // Arrange
      const { controller } = fakeController(showing(ask));

      // Act
      renderApp(controller);

      // Assert
      expect(logButtons()).toEqual(["個人", "法人", messages.skipQuestion]);
    });

    it("ask の選択肢をクリックしたとき、その選択肢の番号で回答する", () => {
      // Arrange
      const { controller, answers } = fakeController(showing(ask));
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: "法人" }));

      // Assert
      expect(answers).toEqual([{ option: 1 }]);
    });

    it("ask で「この質問をスキップ」をクリックしたとき、skip を呼ぶ", () => {
      // Arrange
      const { controller, calls } = fakeController(showing(ask));
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: messages.skipQuestion }));

      // Assert
      expect(calls).toEqual(["skip"]);
    });

    it("ask に自由記述で回答したとき、その文で回答する", () => {
      // Arrange
      const { controller, answers } = fakeController(showing(ask));
      renderApp(controller);

      // Act
      fireEvent.input(screen.getByLabelText(messages.answerLabel), { target: { value: "わからない" } });
      fireEvent.click(screen.getByRole("button", { name: messages.send }));

      // Assert
      expect(answers).toEqual([{ text: "わからない" }]);
    });
  });

  describe("finished と stopped", () => {
    const finished: RunState = {
      phase: "finished",
      timeline: [{ kind: "action", action: finish, status: "done" }],
    };
    const stopped: RunState = { phase: "stopped", timeline: [{ kind: "goal", text: "送付先" }, { kind: "stopped" }] };

    it.each<[string, RunState]>([
      ["finished", finished],
      ["stopped", stopped],
    ])("%s で目的を入力して送信したとき、sendGoal を呼ぶ", (_name, state) => {
      // Arrange
      const { controller, calls } = fakeController(state);
      renderApp(controller);

      // Act
      fireEvent.input(screen.getByLabelText(messages.goalLabel), { target: { value: "次の目的" } });
      fireEvent.click(screen.getByRole("button", { name: messages.send }));

      // Assert
      expect(calls).toEqual(["sendGoal:次の目的"]);
    });

    it.each<[string, RunState]>([
      ["finished", finished],
      ["stopped", stopped],
    ])("%s で「最初からやり直す」をクリックしたとき、reset を呼ぶ", (_name, state) => {
      // Arrange
      const { controller, calls } = fakeController(state);
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: messages.restart }));

      // Assert
      expect(calls).toEqual(["reset"]);
    });

    it("stopped のとき、タイムラインに「停止しました」と表示する", () => {
      // Arrange
      const { controller } = fakeController(stopped);

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(messages.stopped)).toBeTruthy();
    });

    it("finished のとき、finish の message をタイムラインに表示する", () => {
      // Arrange
      const { controller } = fakeController(finished);

      // Act
      renderApp(controller);

      // Assert
      expect(within(screen.getByRole("log")).getByText(finish.message)).toBeTruthy();
    });
  });

  describe("failed", () => {
    it.each<[boolean, string[]]>([
      [true, [messages.retry, messages.restart]],
      [false, [messages.restart]],
    ])("failed で再送できるかが %s のとき、問題の文言と %o のボタンを表示する", (canRetry, buttons) => {
      // Arrange
      const { controller } = fakeController({ phase: "failed", problem: "network", canRetry, timeline: [] });

      // Act
      renderApp(controller);

      // Assert
      expect(screen.getByText(problemMessages.network)).toBeTruthy();
      expect(logButtons()).toEqual(buttons);
    });

    it.each<[string, string]>([
      [messages.retry, "retry"],
      [messages.restart, "reset"],
    ])("failed で「%s」をクリックしたとき、%s を呼ぶ", (button, method) => {
      // Arrange
      const { controller, calls } = fakeController({
        phase: "failed",
        problem: "network",
        canRetry: true,
        timeline: [],
      });
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: button }));

      // Assert
      expect(calls).toEqual([method]);
    });
  });

  describe("タイムライン", () => {
    it("目的、説明、回答、停止を、タイムラインの順に表示する", () => {
      // Arrange
      const { controller } = fakeController({
        phase: "showing",
        action: request,
        confirm: false,
        timeline: [
          { kind: "goal", text: "送付先を変えたい" },
          { kind: "action", action: ask, status: "done" },
          { kind: "answer", text: "法人" },
          { kind: "stopped" },
          { kind: "goal", text: "住所を変えたい" },
          { kind: "action", action: request, status: "current" },
        ],
      });

      // Act
      renderApp(controller);

      // Assert
      const log = within(screen.getByRole("log"));
      expect(
        log
          .getAllByText(/^(送付先を変えたい|どちら？|法人|停止しました|住所を変えたい|住所を入力してください)$/)
          .map((e) => e.textContent),
      ).toEqual(["送付先を変えたい", "どちら？", "法人", messages.stopped, "住所を変えたい", request.message]);
    });

    it.each<CardStatus>(["current", "waiting", "done", "skipped", "failed"])(
      "操作の状態が %s のとき、その状態の記号と、画面読み上げ向けの状態の文言を表示する",
      (status) => {
        // Arrange
        const { controller } = fakeController({
          phase: "finished",
          timeline: [{ kind: "action", action: request, status }],
        });

        // Act
        const { container } = renderApp(controller);

        // Assert
        const card = container.querySelector(".annai-chat__card");
        expect(card?.querySelector(".annai-chat__card-symbol")?.textContent).toBe(statusSymbols[status]);
        expect(card?.textContent).toContain(statusLabels[status]);
      },
    );

    it("タイムラインに前の操作と表示中の操作があるとき、表示中の操作にのみボタンを表示する", () => {
      // Arrange
      const { controller } = fakeController({
        phase: "showing",
        action: request,
        confirm: false,
        timeline: [
          { kind: "action", action: { ...request, label: "前の依頼" }, status: "done" },
          { kind: "action", action: request, status: "current" },
        ],
      });

      // Act
      renderApp(controller);

      // Assert
      expect(logButtons()).toEqual([messages.done, messages.skipOperation]);
    });

    it("状態が変わったとき、再描画する", async () => {
      // Arrange
      const { controller, setState } = fakeController({ phase: "sending", timeline: [] });
      renderApp(controller);

      // Act
      setState({ phase: "finished", timeline: [{ kind: "action", action: finish, status: "done" }] });

      // Assert
      expect(await screen.findByText(finish.message)).toBeTruthy();
    });
  });

  describe("annai のカーソル", () => {
    it("cursor があり要素の位置がわかるとき、要素の中央に「annai」と添えたカーソルを表示する", () => {
      // Arrange
      const { controller } = fakeController(operating(clickOperate(1), { target: 1, seq: 1 }));

      // Act
      const { container } = renderApp(controller);

      // Assert
      const cursor = container.querySelector<HTMLElement>(".annai-cursor");
      expect(cursor?.textContent).toBe(messages.cursor);
      expect([cursor?.style.left, cursor?.style.top]).toEqual(["60px", "35px"]);
    });

    it("cursor がないとき、カーソルを表示しない", () => {
      // Arrange
      const { controller } = fakeController(operating(clickOperate(1)));

      // Act
      const { container } = renderApp(controller);

      // Assert
      expect(container.querySelector(".annai-cursor")).toBeNull();
    });

    it("cursor の要素の位置がわからないとき、カーソルを表示しない", () => {
      // Arrange
      const { controller } = fakeController(operating(clickOperate(1), { target: 1, seq: 1 }));

      // Act
      const { container } = renderApp(controller, mapLocator({}));

      // Assert
      expect(container.querySelector(".annai-cursor")).toBeNull();
    });

    it("cursor があった状態から cursor がない状態に変わったとき、カーソルを消す", async () => {
      // Arrange
      const { controller, setState } = fakeController(operating(clickOperate(1), { target: 1, seq: 1 }));
      const { container } = renderApp(controller);

      // Act
      setState({ phase: "finished", timeline: [{ kind: "action", action: finish, status: "done" }] });
      await screen.findByText(finish.message);

      // Assert
      expect(container.querySelector(".annai-cursor")).toBeNull();
    });
  });

  describe("パネル", () => {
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
      renderApp(broken);

      // Assert
      expect(screen.getByRole("alert").textContent).toContain(problemMessages.unexpected);
    });

    it("折りたたむボタンをクリックしたとき、パネルを非表示にして開くボタンを表示する", () => {
      // Arrange
      const { controller } = fakeController({ phase: "idle" });
      renderApp(controller);

      // Act
      fireEvent.click(screen.getByRole("button", { name: messages.collapse }));

      // Assert
      expect(screen.queryByRole("region", { name: messages.title })).toBeNull();
      expect(screen.getByRole("button", { name: messages.expand })).toBeTruthy();
    });

    it("折りたたんだ後に開くボタンをクリックしたとき、入力中の目的を保持したままパネルを表示する", () => {
      // Arrange
      const { controller } = fakeController({ phase: "idle" });
      renderApp(controller);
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
});
