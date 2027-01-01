import { describe, expect, it } from "vitest";
import { toSendablePage } from "#/model/sendable-page.ts";

const basePage = {
  url: "https://shop.example/mypage",
  title: "会員トップ",
  format: "page-agent/1",
  content: "[0]<button >送る />",
};

describe("toSendablePage", () => {
  it.each([
    ["https://shop.example/mypage?token=abc", "https://shop.example/mypage"],
    ["https://shop.example/mypage#section", "https://shop.example/mypage"],
    ["https://shop.example:8443/a/b?x=1#y", "https://shop.example:8443/a/b"],
  ])("URL が %s のとき、%s にする", (url, expected) => {
    // Arrange
    const page = { ...basePage, url };

    // Act
    const sendable = toSendablePage(page);

    // Assert
    expect(sendable.url).toBe(expected);
  });

  it.each(["[0]<input type=password name=pw />", "[0]<input type='password' />", '[0]<input type="PASSWORD" />'])(
    "content にパスワード欄 %s が含まれるとき、throw する",
    (content) => {
      // Arrange
      const page = { ...basePage, content };

      // Act
      const act = () => toSendablePage(page);

      // Assert
      expect(act).toThrow();
    },
  );

  it("パスワードという文字列のみがあるとき、throw しない", () => {
    // Arrange
    const page = { ...basePage, content: "パスワードを忘れた方 password reset" };

    // Act
    const sendable = toSendablePage(page);

    // Assert
    expect(sendable.content).toBe(page.content);
  });
});
