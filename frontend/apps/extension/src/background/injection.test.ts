import { describe, expect, it } from "vitest";
import { originPattern, toggleOrInject } from "#/background/injection.ts";

describe("originPattern", () => {
  it.each([
    ["httpsのページのとき", "https://shop.example/contract?id=1", "https://shop.example/*"],
    ["ポートのあるhttpのページのとき", "http://localhost:5173/a", "http://localhost:5173/*"],
    ["chromeのページのとき", "chrome://extensions", undefined],
    ["ファイルのとき", "file:///tmp/a.html", undefined],
    ["URLがないとき", undefined, undefined],
    ["URLとして読めないとき", "not a url", undefined],
  ])("%s、%sを返す", (_, url, expected) => {
    // act
    const pattern = originPattern(url);

    // assert
    expect(pattern).toBe(expected);
  });
});

describe("toggleOrInject", () => {
  it.each<[string, () => Promise<unknown>, "toggled" | "injected", number]>([
    ["開閉したと返事が来たとき", async () => ({ toggled: true }), "toggled", 0],
    ["受け取る content script がいないとき", () => Promise.reject(new Error("no receiver")), "injected", 1],
    ["返事の形が合わないとき", async () => undefined, "injected", 1],
  ])("%s、%s になり、入れた回数が %i になる", async (_, sendToggle, expected, injections) => {
    // arrange
    let injected = 0;
    const inject = async (): Promise<void> => {
      injected += 1;
    };

    // act
    const result = await toggleOrInject({ sendToggle, inject });

    // assert
    expect(result).toBe(expected);
    expect(injected).toBe(injections);
  });
});
