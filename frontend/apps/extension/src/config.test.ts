import { describe, expect, it } from "vitest";
import { apiBaseUrl, hostPermission } from "#/config.ts";

describe("apiBaseUrl", () => {
  it.each([
    ["設定がないとき", undefined, "http://localhost:8080"],
    ["空のとき", "", "http://localhost:8080"],
    ["末尾に/があるとき", "https://api.example/", "https://api.example"],
    ["パスがあるとき", "https://api.example/annai", "https://api.example/annai"],
  ])("%s、%sを返す", (_, value, expected) => {
    // act
    const url = apiBaseUrl(value);

    // assert
    expect(url).toBe(expected);
  });
});

describe("hostPermission", () => {
  it("パスのあるURLのとき、オリジンのパターンを返す", () => {
    // act
    const pattern = hostPermission("https://api.example/annai");

    // assert
    expect(pattern).toBe("https://api.example/*");
  });
});
