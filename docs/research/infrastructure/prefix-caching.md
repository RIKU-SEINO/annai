# Prefix caching

## 概要

前のリクエストと先頭が同じ部分のKV cacheを残しておき、次のリクエストで計算し直さずに使い回す。vLLMの設定で有効にでき、効果はpromptの並び順で決まる。

## 目的

annaiの入力は数千〜1万tokenと長く、TTFTの大半は、入力を読む処理（prefill）にかかる。しかも同じRunでは、system promptやタスクや前の手順を、手順ごとに毎回読み直している。そこで、前と同じ部分の計算を省き、TTFTを短くする。

## 手順

1. system prompt、タスク、前の手順、今の画面の構造の順に並べる
2. prefix cachingの有効と無効で、TTFTを比べる
3. 画面の構造を先頭に置いた場合と比べる

## 仕組み

### prefillは入力の長さに比例して重い

まず、TTFTの中身を見る。prefillでは、入力の全tokenをまとめて計算し、各tokenのkeyとvalueを作る。重みの数を $N$、入力の長さを $L$ とすると、計算の回数はおよそ $2NL$ になる。GPUの実効の計算速度を $F$ とすると、prefillの時間は次のようになる。

$$T_{\text{prefill}} \approx \frac{2NL}{F}$$

重みが30億個で、入力が1万tokenなら、$2NL$ は約 $6 \times 10^{13}$ 回になる。$F$ が毎秒100兆回なら、約0.6秒かかる。さらに、attentionの計算は $L$ の2乗で増えるので、入力が長いほどこの見積もりより重くなる。annaiの出力は短いので、この時間が待ち時間の大半を占める。

### 先頭が同じなら、keyとvalueも同じ

そこで、前のリクエストで作ったkeyとvalue（KV cache）を使い回すことを考える。言語モデルのattentionでは、各tokenはそれより前のtokenだけを見る。そのため、あるtokenのkeyとvalueは、先頭からそのtokenまでの並びだけで決まる。

したがって、2つの入力の先頭 $P$ tokenが同じなら、その部分のKV cacheも同じになり、計算し直すのは残りだけで済む。TTFTは次のようになる。

$$\mathrm{TTFT} \approx \frac{2N(L - P)}{F}$$

式から、TTFTは入力の全体の長さではなく、一致しない部分の長さ $L - P$ に比例すると読める。

逆に、途中で1tokenでも違えば、その後ろはすべて計算し直す。vLLMは、KV cacheを一定のtoken数のblockに分け、各blockを、そのblockのtokenと前のblockのhashから作ったhashで探す。そのため、先頭から続けて一致したblockだけが使われる。

### 並べ方で、使い回せる長さが決まる

では、annaiの入力では、どこまで一致するか。手順 $k$ の入力を、system prompt、タスク、1〜$k-1$ 番目の手順のaction、手順 $k$ の画面の構造の順に並べるとする。手順 $k-1$ の入力とは、$k-2$ 番目のactionまでが一致する。つまり、履歴を画面の構造より前に置けば、前の手順までの履歴を、手順をまたいで使い回せる。また、system promptはどのRunでも同じなので、Runをまたいで使い回せる。

次の図は、手順 $k-1$ と手順 $k$ の入力を並べたものだ。先頭から履歴までの $P$ tokenは一致するので、KV cacheを使い回せる。一方、$k-1$ 番目のactionから後ろの $L-P$ tokenは、計算し直す。

<p align="center"><img src="images/prefix-caching.svg" alt="手順 k−1 と手順 k の入力で、先頭から履歴までが一致し、その後ろを計算し直す"></p>

たとえば、system promptが1,500token、タスクと履歴が500token、画面の構造が8,000tokenなら、使い回せるのは最大で約2,000tokenで、prefillの計算は約2割減る。一方、画面の構造を先頭に置くと、画面は手順ごとに変わるので、ほとんど使い回せない。

### 残せる量は、KV cacheの大きさで決まる

ただし、KV cacheはGPUのメモリに置くので、残せる量には限りがある。1tokenあたりの大きさは、次のようになる。

$$S_{\text{token}} = 2 \times n_{\text{layer}} \times n_{\text{kv\_head}} \times d_{\text{head}} \times b$$

先頭の2はkeyとvalueの2つを、$b$ は1個のbyte数を表す。多くの公開モデルは、いくつかのattentionのheadで1組のkeyとvalueを共有する（GQA）。そのため、大きさはattentionのheadの数ではなく、KVのheadの数 $n_{\text{kv\_head}}$ で決まる。$n_{\text{layer}} = 36$、$n_{\text{kv\_head}} = 2$、$d_{\text{head}} = 128$ で、bf16なら、1tokenで約37KBになり、1つのRunの2,000token分は約74MBになる。

動いているリクエストのKV cacheが優先されるので、メモリが足りなくなると、使われていないblockが、最後に使われたのが古い順に捨てられる。

## 考察すること

- 画面の構造のうち、手順をまたいで一致する部分はどれだけあり、TTFTをどこまで縮められるのか
- 履歴を画面の構造より前に置くと、正解率はなぜ変わりうるのか
- 使い回したKV cacheで出したactionと、計算し直したときのactionの差は、何によって生まれるのか
- 同時に動くRunが増えると、cacheのヒット率は何によって下がるのか

## 参考

- Automatic Prefix Caching（vLLM）
  - https://docs.vllm.ai/en/stable/design/prefix_caching/
  - KV cacheをblockに分け、hashで探して使い回す仕組みと、blockを捨てる順番
- SGLang: Efficient Execution of Structured Language Model Programs（Zheng et al., 2023）
  - https://arxiv.org/abs/2312.07104
  - 複数の呼び出しの間で、KV cacheを木の形で持って使い回す方法（RadixAttention）
- GQA: Training Generalized Multi-Query Transformer Models from Multi-Head Checkpoints（Ainslie et al., 2023）
  - https://arxiv.org/abs/2305.13245
  - keyとvalueのheadを共有する仕組みと、それがKV cacheの大きさと出力の質に与える影響
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。5.5節「KVキャッシュ」、8.3節「Grouped-Query Attention（GQA）」
  - KVキャッシュの実装と、GQAでKVキャッシュが小さくなる仕組み
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - promptの計算結果を使い回す手法

## 結果

まだ試していない。
