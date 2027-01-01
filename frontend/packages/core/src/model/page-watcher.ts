// PageWatcher は、表示中の操作を組み立て直すページの変化を監視するインターフェースを表す。
export interface PageWatcher {
  // watch は、URL の変化か、要素のインデックス targets の要素の操作を検知すると onChanged を1回呼ぶように監視し、監視を解除する関数を返す。
  watch(targets: readonly number[], onChanged: () => void): () => void;
}
