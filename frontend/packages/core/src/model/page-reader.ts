import type { RawPage } from "#/model/sendable-page.ts";

// PageReader は、画面を読み取るインターフェースを表す。
// 実装は、入力欄の値と annai 自身の UI を除いて返す。
export interface PageReader {
  // read は、読み取った時点の画面を返す。
  read(): Promise<RawPage>;
}

// Rect は、画面の中の要素の位置と大きさを、表示領域の左上からの px で表す。
export type Rect = Readonly<{ left: number; top: number; width: number; height: number }>;

// TargetLocator は、最後に読み取った画面の要素のインデックスから、要素の位置を引くインターフェースを表す。
export interface TargetLocator {
  // rectOf は、要素のインデックス target の要素の位置を返す。
  rectOf(target: number): Rect | undefined;
}
