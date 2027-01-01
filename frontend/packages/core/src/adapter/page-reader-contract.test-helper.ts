import { afterAll, beforeAll, describe, expect, it } from "vitest";
import type { PageReaderDeps } from "#/adapter/create-page-reader.ts";
import { ElementIndex } from "#/adapter/element-index.ts";
import type { PageReader } from "#/model/page-reader.ts";

// PageReaderContract は、契約のテストに渡す、PageReader の実装ごとの違いを表す。
export type PageReaderContract = Readonly<{
  // format は、読み取った画面の format に入る値を表す。
  format: string;
  // create は、deps で読み取る PageReader を生成する。
  create: (deps: PageReaderDeps) => PageReader;
  // indexOf は、content の中で text を含む要素のインデックスを返す。
  indexOf: (content: string, text: string) => number | undefined;
}>;

// ownUiText は、annai 自身の UI に表示するテキストを表す。
const ownUiText = "annai-own-ui";

// setUp は、架空のページ html と annai 自身の UI を描画し、PageReader を生成する。
function setUp(contract: PageReaderContract, html: string) {
  document.body.innerHTML = html;
  const host = document.createElement("div");
  document.body.append(host);
  const shadow = host.attachShadow({ mode: "open" });
  shadow.innerHTML = `<section><p>${ownUiText}</p><button>${ownUiText}-button</button></section>`;
  const elements = new ElementIndex();
  const reader = contract.create({ document, elements, ownRoot: host });
  return { reader, elements };
}

// stubLayout は、要素の大きさをすべて 100px 四方にし、元に戻す関数を返す。
// happy-dom はレイアウトを計算しないため、スタブしないと要素が非表示とみなされ、読み取りから除外される。
export function stubLayout(): () => void {
  const rect = new DOMRect(0, 0, 100, 100);
  const overrides: Record<string, PropertyDescriptor> = {
    offsetWidth: { get: () => 100, configurable: true },
    offsetHeight: { get: () => 100, configurable: true },
    getClientRects: { value: () => [rect], configurable: true },
    getBoundingClientRect: { value: () => rect, configurable: true },
    checkVisibility: { value: () => true, configurable: true },
  };
  const originals = Object.keys(overrides).map(
    (key) => [key, Object.getOwnPropertyDescriptor(HTMLElement.prototype, key)] as const,
  );
  Object.defineProperties(HTMLElement.prototype, overrides);
  return () => {
    for (const [key, original] of originals) {
      if (original === undefined) Reflect.deleteProperty(HTMLElement.prototype, key);
      else Object.defineProperty(HTMLElement.prototype, key, original);
    }
  };
}

// describePageReaderContract は、どの PageReader の実装も満たす契約を検証するテストを登録する。
export function describePageReaderContract(name: string, contract: PageReaderContract): void {
  describe(`${name}（PageReader の契約）`, () => {
    let restoreLayout: () => void = () => {};
    beforeAll(() => {
      restoreLayout = stubLayout();
    });
    afterAll(() => restoreLayout());

    it("読み取ったとき、format に取得形式が入る", async () => {
      // Arrange
      const { reader } = setUp(contract, `<button>送る</button>`);

      // Act
      const page = await reader.read();

      // Assert
      expect(page.format).toBe(contract.format);
    });

    it.each([
      ["input の初期値", `<input name="nm" value="架空太郎">`, "架空太郎"],
      ["type=email の初期値", `<input type="email" name="em" value="taro@example.invalid">`, "taro@example.invalid"],
      ["textarea の初期値", `<textarea name="memo">架空の備考</textarea>`, "架空の備考"],
      ["contenteditable の文章", `<div contenteditable="true"><p>架空の下書き</p></div>`, "架空の下書き"],
      [
        "contenteditable の入れ子の文章",
        `<div contenteditable><div><span>架空の入れ子</span></div></div>`,
        "架空の入れ子",
      ],
    ])("%s があるとき、その値が content に入らない", async (_name, html, secret) => {
      // Arrange
      const { reader } = setUp(contract, `<form>${html}<button>送る</button></form>`);

      // Act
      const page = await reader.read();

      // Assert
      expect(page.content).not.toContain(secret);
      expect(page.content).toContain("送る");
    });

    it("利用者が入力欄に入力したとき、その値が content に入らない", async () => {
      // Arrange
      const { reader } = setUp(contract, `<input name="nm"><button>送る</button>`);
      const input = document.querySelector("input");
      if (input === null) throw new Error("input not found");
      input.value = "架空の入力";

      // Act
      const page = await reader.read();

      // Assert
      expect(page.content).not.toContain("架空の入力");
    });

    it("パスワード欄があるとき、要素ごと content に入らない", async () => {
      // Arrange
      const { reader } = setUp(
        contract,
        `<input type="password" name="pw" value="kakuu-pass"><button>ログイン</button>`,
      );

      // Act
      const page = await reader.read();

      // Assert
      expect(page.content).not.toContain("kakuu-pass");
      expect(page.content).not.toContain("password");
      expect(page.content).toContain("ログイン");
    });

    it.each(["submit", "button", "reset"])("type=%s の input があるとき、ボタンの名前の value は残る", async (type) => {
      // Arrange
      const { reader } = setUp(contract, `<input type="${type}" value="申し込む">`);

      // Act
      const page = await reader.read();

      // Assert
      expect(page.content).toContain("申し込む");
    });

    it("annai 自身の UI があるとき、その文言が content に入らない", async () => {
      // Arrange
      const { reader } = setUp(contract, `<button>架空のボタン</button>`);

      // Act
      const page = await reader.read();

      // Assert
      expect(page.content).not.toContain(ownUiText);
    });

    it.each([
      ["リンク", `<a href="/kakuu">架空のリンク</a><button>架空のボタン</button>`, "架空のリンク"],
      ["ボタン", `<a href="/kakuu">架空のリンク</a><button>架空のボタン</button>`, "架空のボタン"],
    ])("%s を読み取ったとき、content のインデックスからその要素を引ける", async (_name, html, text) => {
      // Arrange
      const { reader, elements } = setUp(contract, html);

      // Act
      const page = await reader.read();

      // Assert
      const index = contract.indexOf(page.content, text);
      expect(index).toBeDefined();
      expect(index === undefined ? undefined : elements.elementOf(index)?.textContent).toBe(text);
    });
  });
}
