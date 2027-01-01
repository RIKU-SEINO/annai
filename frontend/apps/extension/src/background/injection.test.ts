import { describe, expect, it } from "vitest";
import { originPattern, toggleOrInject } from "#/background/injection.ts";

describe("originPattern", () => {
  it.each([
    ["httpsのページのとき", "https://shop.example/contract?id=1", "https://shop.example/*"],
    ["ポートのあるhttpのページのとき", "http://localhost:5173/a", "http://localhost:5173/*"],
    ["chromeのページのとき", "chrome://extensions", undefined],
    ["fileのURLのとき", "file:///tmp/a.html", undefined],
    ["URLがないとき", undefined, undefined],
    ["URLとして解析できないとき", "not a url", undefined],
  ])("%s、%sを返す", (_, url, expected) => {
    // act
    const pattern = originPattern(url);

    // assert
    expect(pattern).toBe(expected);
  });
});

describe("toggleOrInject", () => {
  it.each<[string, () => Promise<unknown>, "toggled" | "injected", number]>([
    ["開閉したという応答を受信したとき", async () => ({ toggled: true }), "toggled", 0],
    ["受信する content script がないとき", () => Promise.reject(new Error("no receiver")), "injected", 1],
    ["応答の形式が合わないとき", async () => undefined, "injected", 1],
  ])("%s、%s になり、注入した回数が %i になる", async (_, sendToggle, expected, injections) => {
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
