import { describe, expect, it } from "vitest";
import type { Rect } from "#/model/page-reader.ts";
import { clusterGap, clusterRects } from "#/ui/highlight/use-element-rect.ts";

// rect は、左端 left、上端 top、幅と高さが 20px の範囲を返す。
function rect(left: number, top: number): Rect {
  return { left, top, width: 20, height: 20 };
}

describe("clusterRects", () => {
  it("間隔が clusterGap の2つの範囲を、1つの範囲にまとめる", () => {
    // Arrange
    const rects = [rect(0, 0), rect(0, 20 + clusterGap)];

    // Act
    const got = clusterRects(rects);

    // Assert
    expect(got).toEqual([{ left: 0, top: 0, width: 20, height: 40 + clusterGap }]);
  });

  it("間隔が clusterGap より1px広い2つの範囲を、別の範囲のままにする", () => {
    // Arrange
    const rects = [rect(0, 0), rect(0, 21 + clusterGap)];

    // Act
    const got = clusterRects(rects);

    // Assert
    expect(got).toEqual(rects);
  });

  it("離れた2つの範囲が、あとの範囲でつながるとき、3つを1つの範囲にまとめる", () => {
    // Arrange
    const rects = [rect(0, 0), rect(0, 80), rect(0, 40)];

    // Act
    const got = clusterRects(rects);

    // Assert
    expect(got).toEqual([{ left: 0, top: 0, width: 20, height: 100 }]);
  });

  it("縦は近いが横が離れた2つの範囲を、別の範囲のままにする", () => {
    // Arrange
    const rects = [rect(0, 0), rect(200, 0)];

    // Act
    const got = clusterRects(rects);

    // Assert
    expect(got).toEqual(rects);
  });
});
