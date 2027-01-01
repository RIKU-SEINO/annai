# Speculative decoding

## 概要

次の数tokenを計算量の小さい方法で推測し、元のモデルで一度にまとめて検証する。推測には、小さいモデル（draft model）に生成させる方法と、入力の中の同じtoken列からコピーする方法（prompt lookup）がある。

## 目的

decodeは1tokenずつしか進まないので、出力のtoken数の分、TPOTが積み重なる。そこで、元のモデルの1回の計算で複数のtokenを生成し、出力の質を変えずにTPOTを短くする。ただし、annaiの出力は短いので、待ち時間の全体がどの程度縮むかも合わせて検証する。

## 手順

1. draft modelを使う場合と、prompt lookupを使う場合を用意する
2. 推測したtokenの受理率と、TPOTを測る
3. 待ち時間の全体を、使わない場合と比べる

## 仕組み

### 数tokenを検証する時間は、1tokenを生成する時間とほぼ同じ

まず、decodeの1stepは、重みをメモリから読み出す時間で決まり、GPUの計算能力の大半は使われていない（[Continuous batching](continuous-batching.md)）。そのため、1つの位置を計算するのと、数個の位置をまとめて計算するのとで、1stepの時間はほとんど変わらない。ただし、この使われていない計算能力は、同時に処理するリクエストが少ないときほど大きい。

そこで、次の $\gamma$ tokenを計算量の小さい方法で推測し、元のモデルに、推測したtokenを付けた入力を1回の計算で処理させる。元のモデルは、各位置での自身の確率を一度に出力するので、推測が正しいかをまとめて検証できる。

### 棄却されても、出力の分布は変わらない

推測したtoken $x$ について、推測した側の確率を $q(x)$、元のモデルの確率を $p(x)$ とする。各位置で、推測したtokenを次の確率で受理する。

$$\min\left(1, \frac{p(x)}{q(x)}\right)$$

棄却した場合、その位置では次の分布からtokenをサンプリングし直し、その後ろの推測は破棄する。

$$p'(x) = \frac{\max(0,\ p(x) - q(x))}{\sum_{x'} \max(0,\ p(x') - q(x'))}$$

$p'$ は、$p$ が $q$ を上回る分のみを集めて正規化し直した分布だ。受理によってtoken $x$ が生成される確率は $\min(p(x), q(x))$ になり、$p'$ がその不足分を補うので、生成されるtokenの分布は、元のモデルのみでdecodeした場合と同じになる。greedyで選ぶ場合は、元のモデルの一番確率の高いtokenと一致する位置まで受理すればよい。

各推測が独立に確率 $\alpha$ で受理されるとすると、元のモデルの1回の計算で生成されるtoken数の期待値は、次のようになる。

$$\mathbb{E}[\text{token数}] = \frac{1 - \alpha^{\gamma + 1}}{1 - \alpha}$$

分子の $\gamma + 1$ は、すべて受理したときに、元のモデルが最後の位置から1token追加する分を含む。$\alpha$ が1に近いほど期待値は $\gamma + 1$ に近づき、$\alpha = 0$ であっても、サンプリングし直しで1tokenは進む。たとえば $\alpha = 0.8$、$\gamma = 4$ の場合、約3.4tokenになる。

次の図は、$\gamma = 4$ の1回の検証で、3つ目の推測が棄却された場合を示す。$x_1$ と $x_2$ は受理し、$x_3$ を棄却して $p'$ から $y_3$ をサンプリングし直し、その後ろの $x_4$ は破棄する。その結果、元のモデルの1回の計算で3token進む。なお、すべて受理したときは、5つ目の位置の確率 $p$ から1token追加し、5token進む。

<p align="center"><img src="images/speculative-decoding.svg" alt="4つの推測のうち、2つを受理し、3つ目を棄却してサンプリングし直し、4つ目を破棄する"></p>

### 出力が短いannaiでは、縮むのはdecodeの分のみ

ただし、速くなるのはdecodeのみで、TTFTは変わらない。decodeの速さが $s$ 倍になると、待ち時間は次のようになる。

$$\text{待ち時間} \approx \mathrm{TTFT} + \frac{(\text{出力のtoken数} - 1) \times \mathrm{TPOT}}{s}$$

たとえば、TTFTが0.6秒、TPOTが15ms、出力が20tokenの場合、decodeの分は約0.29秒で、全体の約3割だ。$s = 2$ であっても、全体は約0.89秒から約0.74秒になり、約16%しか縮まない。annaiは入力が長く出力が短いので、効果は小さいと見込める。さらに、draft modelを使う場合は、draft modelも長い入力をprefillする必要があり、その分TTFTが伸びる。

### 入力からコピーすれば、draft modelは不要になる

一方、annaiのactionは、入力に含まれる要素の文言をコピーすることが多い。たとえば、入力欄に入力する値や、クリックするボタンの名前は、画面の構造や目的の中にそのまま現れる。そこで、prompt lookupは、出力の最後の数token（n-gram）と同じtoken列を入力の中から検索し、その続きを推測として使う。

この方法は、draft modelを動かさないので、追加のprefillもGPUのメモリも不要で、推測のコストはtoken列を検索する分のみになる。ただし、同じtoken列が入力に何度も現れると、違う続きをコピーして棄却されることがある。

## 考察すること

- 推測したtokenの受理率は、actionのJSONのどの位置で高く、どの位置で低いのか
- 入力からコピーするのみで推測が受理されることは、モデルの出力が入力のどこに依っているかについて何を示すのか
- 推測するtoken数を増やすと、TPOTが縮む分と無駄になる計算は、それぞれ何で決まるのか
- 同時リクエスト数が増えると、TPOTが縮む幅はなぜ変わるのか

## 参考

- Fast Inference from Transformers via Speculative Decoding（Leviathan et al., 2022）
  - https://arxiv.org/abs/2211.17192
  - 推測したtokenを受理する確率の決め方と、出力の分布が変わらない理由
- Inference with Reference: Lossless Acceleration of Large Language Models（Yang et al., 2023）
  - https://arxiv.org/abs/2304.04487
  - 入力の文書から出力の続きをコピーし、元のモデルでまとめて検証する方法
- Speculative Decoding（vLLM）
  - https://docs.vllm.ai/en/stable/features/speculative_decoding/
  - vLLMで使える推測の方法と、n-gramやdraft modelの設定
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - decodeを速くする手法の全体像

## 結果

まだ試していない。
