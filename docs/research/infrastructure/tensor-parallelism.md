# Tensor parallelism

## 概要

1つの重みの行列を複数のGPUに分割して配置し、それぞれが一部を計算して、結果を通信でまとめる。1枚のGPUのメモリに収まらない大きさのモデルを動かせる。

## 目的

公開モデルは、大きいほど一般に性能が高い。しかし、GPU1枚のメモリに収まる大きさには限りがある。そこで、モデルを2枚のGPUに分けてロードし、大きいモデルで正解率がどこまで上がるかと、そのときの待ち時間と費用を検証する。

## 手順

1. 1枚に収まるモデルを2枚に分け、TTFTとTPOTとスループットを1枚の場合と比べる
2. 同じモデルを2枚に1つずつロードする場合とも比べる
3. 1枚に収まらない大きさのモデルを動かし、正解率を比べる

## 仕組み

### 重みが1枚のメモリに収まらない

まず、メモリに収まるかどうかを見積もる。重みは、重みの数と1個のbyte数の積に等しいメモリを使い、残りにKV cacheを格納する。たとえば重みが140億個の場合、bf16で28GBになり、24GBのGPUには重みのみで収まらない。

### 行列を分けても、計算結果は同じ

そこで、行列を分けて2枚に配置する。入力を $X$、重みを $A$ とし、$A$ を列で2つに分けると、各GPUは自分の分のみを計算でき、連結すれば元の計算結果になる。

$$XA = X\begin{bmatrix} A_1 & A_2 \end{bmatrix} = \begin{bmatrix} XA_1 & XA_2 \end{bmatrix}$$

Transformerの全結合の層（MLP）は、2つの行列 $A$ と $B$ の間に、要素ごとに計算する活性化関数 $\sigma$ を挟む。そこで、$A$ を列で、$B$ を行で分ける。

$$\sigma(XA)B = \sigma(XA_1)B_1 + \sigma(XA_2)B_2$$

$\sigma$ は要素ごとに計算するので、各GPUは $\sigma(XA_i)B_i$ まで通信せずに計算でき、最後に足し合わせる（all-reduce）のみで済む。次の図のように、GPU 1は $A_1$ と $B_1$ のみを、GPU 2は $A_2$ と $B_2$ のみを保持し、同じ入力 $X$ から部分和を計算する。

<p align="center"><img src="images/tensor-parallelism.svg" alt="GPU 1はAの左の列とBの上の行を、GPU 2はAの右の列とBの下の行を保持し、それぞれの部分和をall-reduceで足す"></p>

同じように、attentionも、headをGPUごとに分ければ同じ形になる。その結果、通信は1つの層あたり、attentionの後とMLPの後の2回になる。また、各GPUは重みとKV cacheを半分ずつ保持する。28GBの重みの場合1枚あたり14GBになり、24GBのGPUに収まって、残りにKV cacheを格納できる。

### 通信があるため、2倍速くはならない

ただし、all-reduceの時間は、GPUを増やしても減らない。1枚で $T_1$ かかる計算を $P$ 枚に分けると、時間はおよそ次のようになる。

$$T_P \approx \frac{T_1}{P} + 2 \, n_{\text{layer}} \, t_{\text{all-reduce}}$$

$P = 2$ の場合 $T_2 \approx T_1/2 + 2 \, n_{\text{layer}} \, t_{\text{all-reduce}}$ で、第2項はGPUを増やしても縮まないので、2枚にしても時間は半分より長くなる。$t_{\text{all-reduce}}$ は、転送する量とGPU間のinterconnectの帯域で決まる。decodeでは、1tokenあたり隠れ層の大きさのベクトルを転送するのみであるため、1回の量は小さいが、回数が多い。一方、prefillでは入力の全tokenの分を転送する。たとえば重みが140億個で、隠れ層の大きさが5,120、48層のモデルの場合、bf16で1万tokenの入力をprefillするとき、1回で約100MBになる。これが96回で約10GBになり、毎秒25GBのinterconnectでは約0.4秒かかる。annaiの入力は長いので、GPU間のinterconnectの帯域がTTFTに直接影響する。

### 同じモデルを並べる方法との違い

一方、1枚に収まるモデルの場合、同じモデルを2枚に1つずつロードする方法もある。この場合、通信は不要で、同時に処理できる件数はほぼ2倍になる。ただし、1件の待ち時間は1枚のときと変わらない。これに対して、Tensor parallelismでは、各GPUが読み出す重みが半分になるので、decodeの1stepは、通信の分を除けば半分近くになる。つまり、Tensor parallelismは1件の待ち時間を縮め、並べる方法は処理できる件数を増やす。

## 考察すること

- 2枚に分けたとき、TTFTとTPOTが半分にならない分は、何で決まるのか
- GPU間のinterconnectの帯域は、prefillとdecodeにそれぞれどう影響するのか
- モデルを大きくすると、annaiのどの種類の誤りが減るのか

## 参考

- Megatron-LM: Training Multi-Billion Parameter Language Models Using Model Parallelism（Shoeybi et al., 2019）
  - https://arxiv.org/abs/1909.08053
  - 行列を列と行で分けて、層ごとの通信を少なくする方法
- Parallelism and Scaling（vLLM）
  - https://docs.vllm.ai/en/stable/serving/parallelism_scaling/
  - vLLMで複数のGPUにモデルを分ける設定と、分け方の選び方
- Kubernetesで動かす生成AI ―大規模言語モデルの本番運用（Huß and Zonca, 2026）
  - オライリー・ジャパン。3.5節「マルチGPU推論」
  - データ並列とモデル並列の違いと、ノードをまたぐ推論
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。9章「推論の最適化」
  - 並列化による推論の高速化

## 結果

まだ試していない。
