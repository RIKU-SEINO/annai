import { describe, expect, it } from "vitest";
import {
  clampPosition,
  clampSize,
  createLayoutController,
  type LayoutStore,
  type PanelLayout,
  type PanelPosition,
  type PanelSize,
  sizeLimits,
} from "#/model/panel-layout.ts";

// fakeStore は、保存した PanelLayout を saved に記録し、load で initial を返す LayoutStore を返す。
function fakeStore(initial?: PanelLayout): { store: LayoutStore; saved: PanelLayout[] } {
  const saved: PanelLayout[] = [];
  return {
    store: {
      load: async () => initial,
      save: async (layout) => {
        saved.push(layout);
      },
    },
    saved,
  };
}

describe("sizeLimits", () => {
  it.each<[string, number, { width: number; height: number }, ReturnType<typeof sizeLimits>]>([
    ["広い画面", 16, { width: 1600, height: 1000 }, { minWidth: 288, minHeight: 192, maxWidth: 640, maxHeight: 900 }],
    [
      "幅の狭い画面",
      16,
      { width: 400, height: 1000 },
      { minWidth: 288, minHeight: 192, maxWidth: 368, maxHeight: 900 },
    ],
    [
      "文字の大きな設定",
      20,
      { width: 1600, height: 1000 },
      { minWidth: 360, minHeight: 240, maxWidth: 800, maxHeight: 900 },
    ],
  ])("%sのとき、下限と上限を文字の大きさと表示領域から計算する", (_name, emPx, viewport, expected) => {
    // Act
    const limits = sizeLimits(emPx, viewport);

    // Assert
    expect(limits).toEqual(expected);
  });
});

describe("clampSize", () => {
  const limits = { minWidth: 288, minHeight: 192, maxWidth: 640, maxHeight: 900 };

  it.each<[string, PanelSize, PanelSize]>([
    ["範囲内の", { width: 400, height: 300 }, { width: 400, height: 300 }],
    ["下限より小さい", { width: 100, height: 50 }, { width: 288, height: 192 }],
    ["上限より大きい", { width: 2000, height: 2000 }, { width: 640, height: 900 }],
  ])("大きさが%sとき、範囲に収めた大きさを返す", (_name, size, expected) => {
    // Act
    const clamped = clampSize(size, limits);

    // Assert
    expect(clamped).toEqual(expected);
  });

  it("上限が下限より小さいとき、上限を返す", () => {
    // Arrange
    const narrow = { minWidth: 288, minHeight: 192, maxWidth: 200, maxHeight: 150 };

    // Act
    const clamped = clampSize({ width: 300, height: 300 }, narrow);

    // Assert
    expect(clamped).toEqual({ width: 200, height: 150 });
  });
});

describe("clampPosition", () => {
  const size = { width: 300, height: 200 };
  const viewport = { width: 1000, height: 800 };

  it.each<[string, PanelPosition, PanelPosition]>([
    ["表示領域内の", { right: 100, bottom: 50 }, { right: 100, bottom: 50 }],
    ["右下にはみ出す", { right: -20, bottom: -10 }, { right: 0, bottom: 0 }],
    ["左上にはみ出す", { right: 900, bottom: 700 }, { right: 700, bottom: 600 }],
  ])("位置が%sとき、表示領域に収めた位置を返す", (_name, position, expected) => {
    // Act
    const clamped = clampPosition(position, size, viewport);

    // Assert
    expect(clamped).toEqual(expected);
  });

  it("パネルが表示領域より大きいとき、右下に寄せる", () => {
    // Act
    const clamped = clampPosition({ right: 50, bottom: 50 }, { width: 1200, height: 900 }, viewport);

    // Assert
    expect(clamped).toEqual({ right: 0, bottom: 0 });
  });
});

describe("createLayoutController", () => {
  it.each<[boolean, boolean]>([
    [false, true],
    [true, false],
  ])("折りたたんでいるかが %s のとき、toggle すると %s にして保存する", (collapsed, expected) => {
    // Arrange
    const { store, saved } = fakeStore();
    const layout = createLayoutController(store);
    if (collapsed) layout.setCollapsed(true);

    // Act
    layout.toggle();

    // Assert
    expect(layout.getState().collapsed).toBe(expected);
    expect(saved.at(-1)).toEqual({ collapsed: expected });
  });

  it("大きさを渡さずに配置したとき、大きさを変えない", () => {
    // Arrange
    const { store } = fakeStore();
    const layout = createLayoutController(store);
    layout.place({ position: { right: 10, bottom: 10 }, size: { width: 400, height: 300 } });

    // Act
    layout.place({ position: { right: 50, bottom: 60 } });

    // Assert
    expect(layout.getState()).toEqual({
      collapsed: false,
      position: { right: 50, bottom: 60 },
      size: { width: 400, height: 300 },
    });
  });

  it("保存した状態があるとき、restore するとその状態にする", async () => {
    // Arrange
    const saved: PanelLayout = { collapsed: true, position: { right: 20, bottom: 30 } };
    const layout = createLayoutController(fakeStore(saved).store);

    // Act
    await layout.restore();

    // Assert
    expect(layout.getState()).toEqual(saved);
  });

  it("読み込みを待つ間に折りたたんだとき、読み込んだ状態を使わない", async () => {
    // Arrange
    const layout = createLayoutController(fakeStore({ collapsed: false, position: { right: 1, bottom: 1 } }).store);
    const restoring = layout.restore();

    // Act
    layout.setCollapsed(true);
    await restoring;

    // Assert
    expect(layout.getState()).toEqual({ collapsed: true });
  });

  it("保存に失敗したとき、表示は変更した状態のままにする", async () => {
    // Arrange
    const layout = createLayoutController({
      load: async () => undefined,
      save: () => Promise.reject(new Error("quota")),
    });

    // Act
    layout.toggle();
    await new Promise((resolve) => setTimeout(resolve, 0));

    // Assert
    expect(layout.getState().collapsed).toBe(true);
  });
});
