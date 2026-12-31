import type { RawPage } from "#/model/sendable-page.ts";

// PageReader は、いまの画面を読み取る部品を表す。
// 実装は、入力欄の値と annai 自身の UI を除いて返す。
export interface PageReader {
  // read は、いまの画面を読み取って返す。
  read(): Promise<RawPage>;
}

// Rect は、画面の中の要素の位置と大きさを、表示領域の左上からの px で表す。
export type Rect = Readonly<{ left: number; top: number; width: number; height: number }>;

// TargetLocator は、最後に読み取った画面の番号から、要素の位置を引く部品を表す。
export interface TargetLocator {
  // rectOf は、番号 target の要素の位置を返す。要素がなければ返さない。
  rectOf(target: number): Rect | undefined;
}
