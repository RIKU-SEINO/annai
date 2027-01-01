# SFT

## 概要

正解のactionを付けたデータで、公開モデルを学習させる。学習のしかたは[LoRA](lora.md)を使う。ほかのモデルの改善（DAgger、DPO、GRPO、量子化）は、ここで作ったモデルを出発点にする。

## 目的

小さい公開モデルは、そのままではannaiのJSONの形や要素の選び方を知らない。そこで、annaiの正解例で学習させ、正解率を上げる。

## 手順

1. 架空のサイトで、画面の構造と目的に正解のactionを付けたデータを作る
2. 公開モデルを学習させる
3. 学習に使っていないサイトで、学習前のモデルと外部LLMと正解率を比べる
4. データ件数とモデルの大きさを1つずつ変えて比べる

## 仕組み

### モデルが出力するもの

まず、学習する対象を確認する。言語モデルは、それまでのtokenを入力として、次に来るtokenの確率を出力する。annaiのactionも、次のようなJSONを、tokenの列として1つずつ生成している。

```json
{"type": "click", "target": 12}
```

したがって、入力 $x$（画面の構造と目的）に対して、正解 $y = (y_1, \dots, y_n)$ 全体が生成される確率は、各tokenの確率の積になる。

$$p_\theta(y \mid x) = \prod_{t=1}^{n} p_\theta(y_t \mid x, y_{\lt t})$$

### 何を小さくするか

SFTの目標は、この正解全体の確率 $p_\theta(y \mid x)$ を大きくすることだ。ただ、積のままでは扱いにくい。そこで対数を取って和にし、符号を反対にしたものを損失として小さくする（交差エントロピー）。

$$L_{\text{SFT}}(\theta) = -\log p_\theta(y \mid x) = -\sum_{t=1}^{n} \log p_\theta(y_t \mid x, y_{\lt t})$$

たとえば `12` の位置で、正解の `12` の確率が0.3の場合、その位置の損失は $-\log 0.3 \approx 1.2$ になる。確率が0.9まで上がれば、損失は約0.1まで下がる。

なお、損失は $y$ の部分のみで計算し、画面の構造 $x$ の部分は含めない。また学習のときは、各位置の「それまでのtoken」$y_{\lt t}$ に、モデルの出力ではなく正解を入力する（teacher forcing）。したがって、各位置の入力を1tokenずらしたものが、その位置の正解になる。

<p align="center"><img src="images/sft.svg" alt="入力を1tokenずらしたものを正解にし、xの部分を除いた各位置で損失を取る図"></p>

### 重みの更新のしかた

では、この損失を小さくするには、重みをどちらの向きに更新すればよいか。各位置で、モデルは語彙の大きさのベクトル $z$（logit）を出力し、softmaxで確率 $p$ に変えている。正解のtokenの位置のみ1のベクトルを $e_y$ とすると、損失のlogitについての勾配は次の形になる。

$$\frac{\partial L}{\partial z} = p - e_y$$

勾配と反対の向きに更新するので、正解のtokenでは $p - 1 \lt 0$ となり、logitは上がる。一方、ほかのtokenでは $p \gt 0$ であるため、logitは下がり、確率が高かったものほど強く下がる。この勾配を誤差逆伝播で各層の重み $\theta$ まで伝え、学習率 $\eta$ に応じた大きさで更新する。

$$\theta \leftarrow \theta - \eta \nabla_\theta L_{\text{SFT}}$$

これを多くのデータで繰り返すことで、重みは、正解のactionが生成されやすい値に近づいていく。

## 考察すること

どの手法にも通じる問いは、[README.md](../README.md#共通して考察すること)に書く。

- 少ないデータの学習は、元のモデルに何を足しているのか
- 学習後のモデルとエキスパートの性能の関係は、何で決まるのか
- 正解が複数あるとき、モデルが出力する確率はどうなるのか
- 学習のときと推論のときの違いは、何を引き起こすのか

## 参考

- Finetuned Language Models Are Zero-Shot Learners（Wei et al., 2021）
  - https://arxiv.org/abs/2109.01652
  - 指示を付けた多数のタスクで学習させる、instruction tuningの考え方と効果
- Training language models to follow instructions with human feedback（Ouyang et al., 2022）
  - https://arxiv.org/abs/2203.02155
  - SFTを、RLHFの最初の段階としてどう使うか
- LIMA: Less Is More for Alignment（Zhou et al., 2023）
  - https://arxiv.org/abs/2305.11206
  - 少ないデータのSFTで、モデルの振る舞いがどこまで変わるか
- A Reduction of Imitation Learning and Structured Prediction to No-Regret Online Learning（Ross et al., 2011）
  - https://arxiv.org/abs/1011.0686
  - 模倣学習を、学習のときと推論のときの状態の分布の違いから分析する方法と、DAgger
- ゼロから作るDeep Learning ―Pythonで学ぶディープラーニングの理論と実装（斎藤康毅, 2016）
  - オライリー・ジャパン。4章「ニューラルネットワークの学習」、5章「誤差逆伝播法」
  - 損失関数と勾配から、重みを更新するまでの基礎
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。3.3節「SFT（教師ありファインチューニング）」
  - SFTのデータの形、損失のマスク、パディングを含む実装
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。7章「ファインチューニング」、8章「データセットエンジニアリング」
  - ファインチューニングを選ぶ場面と、学習データの作り方

## 結果

まだ試していない。
