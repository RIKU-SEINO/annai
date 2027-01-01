# Continuous batching

## 概要

1stepごとにbatchを組み直し、完了したリクエストの空きに、待機中のリクエストを追加する。vLLMでは標準で使われ、同時に処理するリクエスト数の上限などを設定で変えられる。

## 目的

GPUはレンタルしている時間に応じて費用がかかるので、1枚で多くのリクエストを処理できるほど、1回の予測の費用は下がる。ただ、同時に処理する数を増やすと、1件ごとの待ち時間は伸びる。そこで、annaiの入力と出力の長さで、同時に処理する数と待ち時間の関係を調べ、待ち時間を保ったまま費用を下げる。

## 手順

1. annaiが送信する長さの入力と出力を用意する
2. 同時リクエスト数を1から増やし、スループットとTTFTとTPOTを測る
3. KV cacheを量子化し、同時に処理できる数と正解率の変化を測る

## 仕組み

### 1件のみでは、GPUの計算能力の大半が使われない

まず、1tokenを生成するのにかかる時間を考える。decodeでは、1tokenごとにすべての重みをGPUのメモリから読み出す。重みが使うメモリを $M_w$、メモリ帯域を $BW$ とすると、1件のみを処理しているときのTPOTは、ほぼ重みを読み出す時間になる。

$$\mathrm{TPOT} \approx \frac{M_w}{BW}$$

重みが30億個の場合はbf16で $M_w = 6$GBになり、$BW$ が毎秒1TBの場合は、読み出すのみで約6msかかる。一方、1tokenの計算は約60億回で、GPUの計算能力からすればごく短い時間で終わる。つまり、1件のみを処理している間、1stepの時間は重みを読み出す時間で決まり、計算能力の大半は使われない。

### まとめて計算し、完了したリクエストをすぐ入れ替える

そこで、複数のリクエストを1つのbatchにまとめ、一度読み出した重みで、すべてのリクエストの次のtokenを同時に計算する。重みを読み出す量は変わらないので、batchが大きくなるまで1stepの時間はほとんど伸びず、スループットは件数に比例して上がる。

ただし、batchをまとめて始めてまとめて終える方法（static batching）では、出力の長さがそろわないとGPUの計算が無駄になる。短い出力のリクエストも、一番長い出力が完了するまでbatchに残り、新しいリクエストはbatchが完了するまで待つからだ。Continuous batchingは、1stepごとにbatchを組み直し、完了したリクエストの代わりに、待機中のリクエストをすぐに追加する。そのため、batchの件数が減ったまま残らない。次の図は、batchの上限が3件のときの2つの方法を比べる。上のstatic batchingでは、AとCが完了した後もbatchの件数が戻らず、DとEはbatchが完了するまで待つ。一方、下のcontinuous batchingでは、Aが完了した次のstepでDを、Cが完了した次のstepでEを追加する。DとEは、追加された最初のstepでprefillを実行し、ほかのリクエストのdecodeと一緒に計算される。

<p align="center"><img src="images/continuous-batching.svg" alt="batchの上限が3件のとき、static batchingでは完了したリクエストの分が空いたまま残り、continuous batchingでは次のstepで待機中のリクエストを追加する"></p>

### 同時に処理できる数は、KV cacheで決まる

では、同時に処理する数はどこまで増やせるか。各リクエストは、それまでのtokenのkeyとvalue（KV cache）を、完了するまでGPUのメモリに保持し続ける。1tokenあたりの大きさは、次のようになる。

$$S_{\text{token}} = 2 \times n_{\text{layer}} \times n_{\text{kv\_head}} \times d_{\text{head}} \times b$$

先頭の2はkeyとvalueの2つを、$b$ は1個のbyte数を表す。たとえば $n_{\text{layer}} = 36$、$n_{\text{kv\_head}} = 2$、$d_{\text{head}} = 128$ で、bf16の場合、1tokenで約37KBになる。annaiの入力は1万token前後であるため、1件で約0.37GBを使う。したがって、推論サーバーが使えるGPUのメモリを $M_{\text{GPU}}$、1件のtoken数を $L$ とすると、同時に保持できる件数の上限は次のようになる。

$$B_{\max} \approx \frac{M_{\text{GPU}} - M_w}{S_{\text{token}} \times L}$$

分子は重みをロードした後の残りのメモリで、実際には計算の途中の値を格納する分も引く。残りが約14GBの場合、$B_{\max}$ は約37件になる。式から、上限を上げるには、重みを小さくするか、1tokenのKV cacheを小さくするか、入力を短くすればよいと分かる。

vLLMはKV cacheを小さなblockに分けて格納するので、リクエストの長さが違っても、メモリの断片化はほとんど起きない。また、KV cacheを8bitに量子化すれば、1件の大きさが半分になり、同時に保持できる数は約2倍になる。

### 件数を増やすと、1件の待ち時間が伸びる

ここで、実際に同時に処理している数が何で決まるかを確認する。1秒に到着するリクエストの数を $\lambda$、1件が到着してからレスポンスを返すまでの時間を $T$ とすると、同時に処理している数 $B$ の平均は次のようになる（Little's law）。

$$B = \lambda T$$

つまり、到着する数が同じであっても、1件の時間が伸びれば、同時に処理する数は増える。$B$ が $B_{\max}$ に達すると、新しいリクエストはKV cacheの空きを待つので、TTFTが伸びる。

一方、件数を増やすと、1stepで読み出すKV cacheも増える。decodeでは、各リクエストが自分のKV cacheをすべて読み出すので、1stepの時間は次のようになる。

$$T_{\text{step}}(B) \approx \frac{M_w + B \times S_{\text{token}} \times L}{BW}$$

annaiの入力は長いので、第2項がすぐに大きくなる。上の例では、$B = 16$ で読み出すKV cacheが約5.9GBになり、重みの6GBとほぼ並ぶ。つまり、TPOTは1件のときの約2倍になる。さらに、新しいリクエストのprefillが同じstepに入ると、そのstepはprefillの分長くなる。したがって、スループットが上がり続けても、1件ごとのTPOTとTTFTは伸びていく。さらに、$T$ が伸びると、$B = \lambda T$ によって $B$ も増え、それがまた $T$ を伸ばす。そのため、到着する数がある値を超えると、待ち時間は急に伸びる。

## 考察すること

- 同時リクエスト数を増やしたとき、TPOTが伸び始める点は何で決まるのか
- 入力が長く出力が短いとき、スループットを抑えているのは、1回の予測のどの処理なのか
- KV cacheが不足したとき、待機させるリクエストの選び方によって、TTFTとTPOTはどう変わるのか
- KV cacheを量子化すると、同時に処理できる数と正解率は、それぞれ何によって変わるのか

## 参考

- Orca: A Distributed Serving System for Transformer-Based Generative Models（Yu et al., 2022）
  - https://www.usenix.org/conference/osdi22/presentation/yu
  - 1stepごとにbatchを組み直すscheduling（iteration-level scheduling）の考え方と、それが必要な理由
- Efficient Memory Management for Large Language Model Serving with PagedAttention（Kwon et al., 2023）
  - https://arxiv.org/abs/2309.06180
  - KV cacheをblockに分けて格納する方法と、それが同時に処理できる数に与える影響
- Optimization and Tuning（vLLM）
  - https://docs.vllm.ai/en/stable/configuration/optimization/
  - 同時に処理する数や1stepで処理するtoken数を決める設定と、メモリが不足したときの振る舞い
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。5.5節「KVキャッシュ」
  - PrefillとDecodeの違いと、KVキャッシュの実装
- Kubernetesで動かす生成AI ―大規模言語モデルの本番運用（Huß and Zonca, 2026）
  - オライリー・ジャパン。4.1節「モデルとランタイムのチューニング」、5.2節「モデルサーバーのメトリクス」
  - vLLMの設定と、TTFTやTPOTの測り方
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - batchの組み方を含む、サービスの側での推論の最適化

## 結果

まだ試していない。
