# Prefill / decodeの分離

## 概要

入力を処理する段階（prefill）と、1tokenずつ生成する段階（decode）を、別のGPUに分ける。prefillで作ったKV cacheは、decodeのGPUへ転送する。

## 目的

annaiの入力は長いので、1件のprefillが長い時間GPUを占める。同じGPUでほかのリクエストがdecodeしていると、その間はtokenが生成されず、TPOTが急に伸びる。そこで、prefillとdecodeが互いに干渉しないようにし、待ち時間のばらつきを減らす。

## 手順

1. 長い入力を送信し続けながら、ほかのリクエストのTPOTの中央値とp99を測る
2. 1枚のGPUのまま、prefillを小さく区切る方法（chunked prefill）を試す
3. 2枚のGPUにprefillとdecodeを分ける方法と比べる

## 仕組み

### prefillは計算で、decodeはメモリ帯域で決まる

まず、2つの処理の性質を比べる。どちらも、1stepごとにすべての重みをメモリから読み出す。違うのは、一度読み出した重みで計算するtoken数だ。prefillは入力の全tokenをまとめて計算するので、annaiの場合は1万token分の計算に重みを再利用できる。一方、decodeは各リクエストで1tokenずつであるため、同時に処理する件数の分しか再利用できない。

GPUは、1byte読み出すあいだに数百回計算できる。したがって、1万tokenのprefillは計算能力で、数件から数十件のdecodeはメモリ帯域で、速さが決まる。重みの数を $N$、入力の長さを $L$、GPUの実効の計算速度を $F$、重みが使うメモリを $M_w$、メモリ帯域を $BW$ とすると、それぞれの時間は次のようになる。

$$T_{\text{prefill}} \approx \frac{2NL}{F}, \qquad \mathrm{TPOT} \approx \frac{M_w}{BW}$$

前者は計算の回数を計算速度で、後者は読み出す量をメモリ帯域で割っている。重みが30億個で、$F$ が毎秒100兆回、$BW$ が毎秒1TBの場合、$T_{\text{prefill}}$ は約0.6秒、1件のみのTPOTは約6msになる。prefillの式にはメモリ帯域が、decodeの式には計算速度が現れないので、速くする手段も別になる。

### 同じGPUで混ぜると、decodeが停止する

そのため、同じGPUで2つを混ぜると、decodeが重いprefillを待つことになる。1stepにprefillが入ると、そのstepの時間は、prefillの計算にかかる時間まで伸びる。たとえば、1万tokenのprefillに0.6秒かかる場合、同じstepで処理されるほかのリクエストは、0.6秒のあいだtokenを生成できない。ふだんのTPOTが15msの場合、その1tokenのみ40倍に伸びる。長い入力が次々に到着すると、この伸びがTPOTのp99に現れる。

### 分ければ停止しないが、KV cacheの転送が必要になる

そこで、prefillとdecodeを別のGPUに分ける。decodeのGPUにはprefillが入らないので、TPOTは伸びない。その代わり、prefillで作ったKV cacheを、decodeのGPUへ転送する必要がある。次の図は、上の段で同じGPUに混ぜた場合を、下の段で分けた場合を示す。混ぜた場合は、Aのprefillが入ったstepの間、Bの次のtokenが生成されない。一方、分けた場合は、GPU 2がBのdecodeを続け、Aのprefillが終わってKV cacheが届いてから、Aのdecodeを加える。

<p align="center"><img src="images/pd-disaggregation.svg" alt="同じGPUではprefillのstepの間decodeが停止し、GPUを分けるとdecodeは停止せず、KV cacheを転送してからAのdecodeを始める"></p>

転送する量は、次のようになる。

$$S_{\text{KV}} = 2 \times n_{\text{layer}} \times n_{\text{kv\_head}} \times d_{\text{head}} \times L \times b$$

先頭の2はkeyとvalueの2つを、$b$ は1個のbyte数を表す。$n_{\text{layer}} = 36$、$n_{\text{kv\_head}} = 2$、$d_{\text{head}} = 128$ で、bf16の場合、1万tokenで約0.37GBになる。GPU間のinterconnectの帯域を $BW_{\text{link}}$ とすると、転送する時間は次のようになり、この時間はTTFTに足される。

$$T_{\text{transfer}} = \frac{S_{\text{KV}}}{BW_{\text{link}}}$$

毎秒25GBのinterconnectの場合は約15ms、毎秒1.25GBのinterconnectの場合は約0.3秒かかる。

したがって、分離が有利になるのは、decodeが停止しないことで減る待ち時間が、$T_{\text{transfer}}$ を上回るときだ。また、prefillとdecodeのGPUの数の比が、到着するリクエストの入力と出力の長さに合わないと、片方のGPUが遊休になる。

### 1枚のGPUでは、prefillを区切る

一方、同じ問題は、GPUを分けずに解くこともできる。chunked prefillは、長い入力を一定のtoken数ずつに区切り、1stepに1区切りのみを、ほかのリクエストのdecodeと一緒に計算する。1stepで計算するtoken数が抑えられるので、ほかのリクエストのTPOTの伸びも抑えられる。

その代わり、1件のprefillは複数のstepに分かれ、そのリクエストのTTFTは少し伸びる。たとえば2,048tokenずつに区切ると、1万tokenの入力は5stepで処理し終える。KV cacheを転送せずに済むので、GPU1枚で試せる。

## 考察すること

- 長い入力が混ざると、TPOTのp99は何によって伸びるのか
- chunked prefillの区切りの大きさは、TTFTとTPOTの間で何を動かすのか
- 分離したとき、prefillとdecodeのGPUの数の比は、何で決まるのか

## 参考

- DistServe: Disaggregating Prefill and Decoding for Goodput-optimized Large Language Model Serving（Zhong et al., 2024）
  - https://arxiv.org/abs/2401.09670
  - prefillとdecodeを分けたときのGPUの割り当て方と、TTFTとTPOTの目標を両方満たす考え方
- Taming Throughput-Latency Tradeoff in LLM Inference with Sarathi-Serve（Agrawal et al., 2024）
  - https://arxiv.org/abs/2403.02310
  - chunked prefillと、decodeを停止せずに新しいリクエストを追加するschedulingの方法
- Disaggregated Prefilling (experimental)（vLLM）
  - https://docs.vllm.ai/en/stable/features/disagg_prefill/
  - vLLMでprefillとdecodeを別のインスタンスに分け、KV cacheを転送する方法
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。5.5節「KVキャッシュ」
  - PrefillとDecodeの違い
- Kubernetesで動かす生成AI ―大規模言語モデルの本番運用（Huß and Zonca, 2026）
  - オライリー・ジャパン。4.5節「分離型サービング」
  - Kubernetesの上で、prefillとdecodeを分けて動かす方法

## 結果

まだ試していない。
