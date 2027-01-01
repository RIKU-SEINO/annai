# Prefix caching

## 概要

前のリクエストと先頭が同じ部分のKV cacheを保持しておき、次のリクエストで再計算せずに再利用する。vLLMの設定で有効にでき、効果はpromptの並び順で決まる。

## 目的

annaiの入力は数千〜1万tokenと長く、TTFTの大半は、入力を処理する段階（prefill）にかかる。しかも同じRunでは、system promptと目的と前のステップを、ステップごとに毎回prefillし直している。そこで、前と同じ部分の計算を省き、TTFTを短くする。

## 手順

1. system prompt、目的、前のステップ、予測の対象の画面の構造の順に並べる
2. prefix cachingの有効と無効で、TTFTを比べる
3. 画面の構造を先頭に配置した場合と比べる

## 仕組み

### prefillの計算量は、入力の長さに比例する

まず、TTFTの内訳を確認する。prefillでは、入力の全tokenをまとめて計算し、各tokenのkeyとvalueを作る。重みの数を $N$、入力の長さを $L$ とすると、計算の回数はおよそ $2NL$ になる。GPUの実効の計算速度を $F$ とすると、prefillの時間は次のようになる。

$$T_{\text{prefill}} \approx \frac{2NL}{F}$$

重みが30億個で、入力が1万tokenの場合、$2NL$ は約 $6 \times 10^{13}$ 回になる。$F$ が毎秒100兆回の場合、約0.6秒かかる。さらに、attentionの計算は $L$ の2乗で増えるので、入力が長いほどこの見積もりより時間がかかる。annaiの出力は短いので、この時間が待ち時間の大半を占める。

### 先頭が同じ場合は、keyとvalueも同じ

そこで、前のリクエストで作ったkeyとvalue（KV cache）を再利用することを考える。言語モデルのattentionでは、各tokenはそれより前のtokenのみを参照する。そのため、あるtokenのkeyとvalueは、先頭からそのtokenまでの並びのみで決まる。

したがって、2つの入力の先頭 $P$ tokenが同じ場合、その部分のKV cacheも同じになり、再計算するのは残りのみで済む。TTFTは次のようになる。

$$\mathrm{TTFT} \approx \frac{2N(L - P)}{F}$$

式から、TTFTは入力の全体の長さではなく、一致しない部分の長さ $L - P$ に比例すると分かる。

逆に、途中で1tokenであっても違えば、その後ろはすべて再計算する。vLLMは、KV cacheを一定のtoken数のblockに分け、各blockを、そのblockのtokenと前のblockのhashから作ったhashで検索する。そのため、先頭から続けて一致したblockのみが使われる。

### 並べ方で、再利用できる長さが決まる

では、annaiの入力では、どこまで一致するか。ステップ $k$ の入力を、system prompt、目的、1〜$k-1$ 番目のステップのaction、ステップ $k$ の画面の構造の順に並べるとする。ステップ $k-1$ の入力とは、$k-2$ 番目のactionまでが一致する。つまり、履歴を画面の構造より前に配置すれば、前のステップまでの履歴を、ステップをまたいで再利用できる。また、system promptはどのRunにおいても同じであるため、Runをまたいで再利用できる。

次の図は、ステップ $k-1$ とステップ $k$ の入力を並べたものだ。先頭から履歴までの $P$ tokenは一致するので、KV cacheを再利用できる。一方、$k-1$ 番目のactionから後ろの $L-P$ tokenは、再計算する。

<p align="center"><img src="images/prefix-caching.svg" alt="ステップ k−1 とステップ k の入力で、先頭から履歴までが一致し、その後ろを再計算する"></p>

たとえば、system promptが1,500token、目的と履歴が500token、画面の構造が8,000tokenの場合、再利用できるのは最大で約2,000tokenで、prefillの計算は約2割減る。一方、画面の構造を先頭に配置すると、画面はステップごとに変わるので、ほとんど再利用できない。

### 保持できる量は、KV cacheの大きさで決まる

ただし、KV cacheはGPUのメモリに格納するので、保持できる量には限りがある。1tokenあたりの大きさは、次のようになる。

$$S_{\text{token}} = 2 \times n_{\text{layer}} \times n_{\text{kv\_head}} \times d_{\text{head}} \times b$$

先頭の2はkeyとvalueの2つを、$b$ は1個のbyte数を表す。多くの公開モデルは、いくつかのattentionのheadで1組のkeyとvalueを共有する（GQA）。そのため、大きさはattentionのheadの数ではなく、KVのheadの数 $n_{\text{kv\_head}}$ で決まる。$n_{\text{layer}} = 36$、$n_{\text{kv\_head}} = 2$、$d_{\text{head}} = 128$ で、bf16の場合、1tokenで約37KBになり、1つのRunの2,000token分は約74MBになる。

処理中のリクエストのKV cacheが優先されるので、メモリが不足すると、参照されていないblockが、LRUの順に破棄される。

## 考察すること

- 画面の構造のうち、ステップをまたいで一致する部分はどの程度あり、TTFTをどこまで縮められるのか
- 履歴を画面の構造より前に配置すると、正解率はなぜ変わりうるのか
- 再利用したKV cacheで生成したactionと、再計算したときのactionの差は、何によって生まれるのか
- 同時に動くRunが増えると、cacheのヒット率は何によって下がるのか

## 参考

- Automatic Prefix Caching（vLLM）
  - https://docs.vllm.ai/en/stable/design/prefix_caching/
  - KV cacheをblockに分け、hashで検索して再利用する仕組みと、blockを破棄する順番
- SGLang: Efficient Execution of Structured Language Model Programs（Zheng et al., 2023）
  - https://arxiv.org/abs/2312.07104
  - 複数の呼び出しの間で、KV cacheを木構造で保持して再利用する方法（RadixAttention）
- GQA: Training Generalized Multi-Query Transformer Models from Multi-Head Checkpoints（Ainslie et al., 2023）
  - https://arxiv.org/abs/2305.13245
  - keyとvalueのheadを共有する仕組みと、それがKV cacheの大きさと出力の質に与える影響
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。5.5節「KVキャッシュ」、8.3節「Grouped-Query Attention（GQA）」
  - KVキャッシュの実装と、GQAでKVキャッシュが小さくなる仕組み
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - promptの計算結果を再利用する手法

## 結果

まだ試していない。
