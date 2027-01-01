# Speculative decoding

## 概要

次の数tokenを安い方法で予想し、元のモデルで一度にまとめて確かめる。予想には、小さいモデル（draft model）に出させる方法と、入力の中の同じ並びから写す方法（prompt lookup）がある。

## 目的

decodeは1tokenずつしか進まないので、出力のtoken数の分だけTPOTが積み重なる。そこで、元のモデルの1回の計算で複数のtokenを出し、出力の質を変えずにTPOTを短くする。ただし、annaiの出力は短いので、待ち時間の全体がどれだけ縮むかも合わせて確かめる。

## 手順

1. draft modelを使う場合と、prompt lookupを使う場合を用意する
2. 予想が受け入れられた割合と、TPOTを測る
3. 待ち時間の全体を、使わない場合と比べる

## 仕組み

### 数tokenを確かめる時間は、1tokenを出す時間とほぼ同じ

まず、decodeの1stepは、重みをメモリから読む時間で決まり、GPUの計算能力は余っている（[Continuous batching](continuous-batching.md)）。そのため、1つの位置を計算するのと、数個の位置をまとめて計算するのとで、1stepの時間はほとんど変わらない。ただし、この余りは、同時に処理するリクエストが少ないときほど大きい。

そこで、次の $\gamma$ tokenを安い方法で予想し、元のモデルに、予想を付けた入力を1回で読ませる。元のモデルは、各位置で自分が出すはずの確率を一度に出すので、予想が正しいかをまとめて確かめられる。

### 外れても、出力の分布は変わらない

予想のtoken $x$ について、予想した側の確率を $q(x)$、元のモデルの確率を $p(x)$ とする。各位置で、予想を次の確率で受け入れる。

$$\min\left(1, \frac{p(x)}{q(x)}\right)$$

外れたら、その位置では次の分布からtokenを選び直し、その後ろの予想は捨てる。

$$p'(x) = \frac{\max(0,\ p(x) - q(x))}{\sum_{x'} \max(0,\ p(x') - q(x'))}$$

$p'$ は、$p$ が $q$ を上回る分だけを集めて割り直した分布だ。受け入れでtoken $x$ が出る確率は $\min(p(x), q(x))$ になり、$p'$ がその足りない分を補うので、出てくるtokenの分布は、元のモデルだけでdecodeした場合と同じになる。greedyで選ぶ場合は、元のモデルの一番確率の高いtokenと一致する所まで受け入れればよい。

各予想が独立に確率 $\alpha$ で受け入れられるとすると、元のモデルの1回の計算で出るtoken数の期待値は、次のようになる。

$$\mathbb{E}[\text{token数}] = \frac{1 - \alpha^{\gamma + 1}}{1 - \alpha}$$

分子の $\gamma + 1$ は、全部受け入れたときに、元のモデルが最後の位置から1token足す分を含む。$\alpha$ が1に近いほど期待値は $\gamma + 1$ に近づき、$\alpha = 0$ でも、引き直しで1tokenは進む。たとえば $\alpha = 0.8$、$\gamma = 4$ なら、約3.4tokenになる。

次の図は、$\gamma = 4$ の1回の往復で、3つ目の予想が退けられた場合を示す。$x_1$ と $x_2$ は受け入れ、$x_3$ を退けて $p'$ から $y_3$ を選び直し、その後ろの $x_4$ は捨てる。その結果、元のモデルの1回の計算で3token進む。なお、全部受け入れたときは、5つ目の位置の確率 $p$ から1token足し、5token進む。

<p align="center"><img src="images/speculative-decoding.svg" alt="4つの予想のうち、2つを受け入れ、3つ目を退けて選び直し、4つ目を捨てる"></p>

### 出力が短いannaiでは、縮むのはdecodeの分だけ

ただし、速くなるのはdecodeだけで、TTFTは変わらない。decodeの速さが $s$ 倍になると、待ち時間は次のようになる。

$$\text{待ち時間} \approx \mathrm{TTFT} + \frac{(\text{出力のtoken数} - 1) \times \mathrm{TPOT}}{s}$$

たとえば、TTFTが0.6秒、TPOTが15ms、出力が20tokenなら、decodeの分は約0.29秒で、全体の約3割だ。$s = 2$ でも、全体は約0.89秒から約0.74秒になり、約16%しか縮まない。annaiは入力が長く出力が短いので、効果は小さいと見込める。さらに、draft modelを使う場合は、draft modelも長い入力をprefillする必要があり、その分TTFTが伸びる。

### 入力から写せば、draft modelは要らない

一方、annaiのactionは、入力にある要素の文言を写すことが多い。たとえば、入力欄に入れる値や、押すボタンの名前は、画面の構造やタスクの中にそのまま現れる。そこで、prompt lookupは、出力の最後の数token（n-gram）と同じ並びを入力の中から探し、その続きを予想として使う。

この方法は、draft modelを動かさないので、追加のprefillもGPUのメモリも要らず、予想の費用は並びを探す分だけになる。ただし、同じ並びが入力に何度も現れると、違う続きを写して外れることがある。

## 考察すること

- 予想が受け入れられる割合は、actionのJSONのどの位置で高く、どの位置で低いのか
- 入力から写すだけで予想が当たることは、モデルの出力が入力のどこに依っているかについて何を示すのか
- 予想するtoken数を増やすと、TPOTが縮む分と無駄になる計算は、それぞれ何で決まるのか
- 同時リクエスト数が増えると、TPOTが縮む幅はなぜ変わるのか

## 参考

- Fast Inference from Transformers via Speculative Decoding（Leviathan et al., 2022）
  - https://arxiv.org/abs/2211.17192
  - 予想を受け入れる確率の決め方と、出力の分布が変わらない理由
- Inference with Reference: Lossless Acceleration of Large Language Models（Yang et al., 2023）
  - https://arxiv.org/abs/2304.04487
  - 入力の文書から出力の続きを写し、元のモデルでまとめて確かめる方法
- Speculative Decoding（vLLM）
  - https://docs.vllm.ai/en/stable/features/speculative_decoding/
  - vLLMで使える予想の方法と、n-gramやdraft modelの設定
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - decodeを速くする手法の全体像

## 結果

まだ試していない。
