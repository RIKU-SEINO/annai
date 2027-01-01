# DPO

## 概要

同じ画面に対する正解のactionと間違ったactionの対を使い、正解の確率を、間違いより相対的に上げる。[SFT](sft.md)の後に使い、学習のしかたは[LoRA](lora.md)を使う。

## 目的

SFTしたモデルであっても、「ご請求先」と「ご連絡先」のように、似た要素を取り違えることがある。SFTは正解の確率を上げるのみで、どの間違いを避けるべきかは直接には学習させない。そこで、モデルが実際に間違えたactionを見せて学習させ、取り違えを減らす。

## 手順

1. SFTしたモデルに架空のサイトで操作させ、間違えた画面を集める
2. 各画面で、正解のactionと、モデルが出力した間違いのactionの対を作る
3. SFTしたモデルを参照モデルにして、DPOで学習させる
4. 似た要素が並ぶ画面で、取り違えの数をSFTのみの場合と比べる

## 仕組み

### 報酬とKLのトレードオフから始める

まず、DPOが解こうとしている問題を確認する。RLHFでは、報酬 $r(x, y)$ を大きくしつつ、参照モデル $p_{\text{ref}}$（ここではSFTしたモデル）から離れすぎないように、次を最大にする。

$$\max_\theta\ \mathbb{E}_{y \sim p_\theta}\left[r(x, y)\right] - \beta\,\mathrm{KL}\left(p_\theta(\cdot \mid x) \,\Vert\, p_{\text{ref}}(\cdot \mid x)\right)$$

$\beta$ が大きいほど、KLの重みが大きくなり、モデルは参照モデルの近くに保たれる。この問題の最適な方策 $p^*$ は、参照モデルの確率に $\exp(r / \beta)$ を掛け、和が1になるように $Z(x)$ で割ったものになる。

$$p^*(y \mid x) = \frac{1}{Z(x)}\, p_{\text{ref}}(y \mid x) \exp\left(\frac{r(x, y)}{\beta}\right),\qquad Z(x) = \sum_{y} p_{\text{ref}}(y \mid x) \exp\left(\frac{r(x, y)}{\beta}\right)$$

報酬の高いactionほど確率が上がり、$\beta$ が大きいほど上がり方が小さくなることが分かる。

### 報酬をモデルの確率で表す

そこで、この関係を報酬について解くと、報酬は、方策と参照モデルの確率の比の対数に $\beta$ を掛けたものと、$x$ のみで決まる定数との和になる。

$$r(x, y) = \beta \log \frac{p^*(y \mid x)}{p_{\text{ref}}(y \mid x)} + \beta \log Z(x)$$

一方、正解 $y_w$ が間違い $y_l$ より好まれる確率は、Bradley-Terryモデルで、報酬の差のsigmoidとして表す。

$$P(y_w \succ y_l \mid x) = \sigma\left(r(x, y_w) - r(x, y_l)\right)$$

ここに上の報酬を代入して差を取ると、$\beta \log Z(x)$ は打ち消し合う。したがって、報酬モデルを別に学習しなくても、モデルの確率のみで、好まれる確率が書ける。この対数尤度の符号を反対にしたものが、DPOの損失になる。

$$L_{\text{DPO}} = -\log \sigma\left(\beta\left[\log\frac{p_\theta(y_w \mid x)}{p_{\text{ref}}(y_w \mid x)} - \log\frac{p_\theta(y_l \mid x)}{p_{\text{ref}}(y_l \mid x)}\right]\right)$$

### 損失の値を追う

たとえば、「ご連絡先」（要素12）をクリックすべき画面で、モデルが「ご請求先」（要素15）をクリックしたとする。このとき、対は次のようになる。

```json
{"type": "click", "target": 12}
{"type": "click", "target": 15}
```

学習の始めは $p_\theta = p_{\text{ref}}$ であるため、括弧の中は0で、損失は $-\log \sigma(0) = \log 2 \approx 0.69$ になる。$\beta = 0.1$ として学習が進み、$y_w$ の対数比が $+2$、$y_l$ の対数比が $-1$ になれば、括弧の中は $0.1 \times 3 = 0.3$ になり、損失は $-\log \sigma(0.3) \approx 0.55$ まで下がる。

なお、2つのactionは `target` の数字のみが違う。それより前のtokenの対数比は、$y_w$ と $y_l$ で同じになり、差を取ると消える。したがって、損失に影響するのは、ほぼ数字のtokenの確率のみだ。

そこで、数字のtokenの確率で、上の例の学習の前後を比べる。参照モデルが要素15に高い確率を付けていても、学習が進むと、12の確率が上がり、15の確率が下がる。

<p align="center"><img src="images/dpo.svg" alt="数字のtokenの確率が、参照モデルから学習後にかけて、12で上がり15で下がる図"></p>

### 勾配は、間違えている対ほど大きい

では、重みはどう更新されるか。モデルが暗に表す報酬を $\hat r_\theta(x, y) = \beta \log \frac{p_\theta(y \mid x)}{p_{\text{ref}}(y \mid x)}$ とおくと、損失の勾配は次の形になる。

$$\nabla_\theta L_{\text{DPO}} = -\beta\, \sigma\left(\hat r_\theta(x, y_l) - \hat r_\theta(x, y_w)\right)\left[\nabla_\theta \log p_\theta(y_w \mid x) - \nabla_\theta \log p_\theta(y_l \mid x)\right]$$

角括弧の中は、$y_w$ の対数確率を上げ、$y_l$ の対数確率を下げる向きだ。その強さには、sigmoidの係数が掛かる。この係数は、モデルが参照モデルと比べて間違いのほうに高い確率を付けているほど1に近く、すでに区別できていれば0に近い。つまり、区別できていない対ほど大きく更新する。

SFTの損失が正解の確率のみを上げるのに対し、DPOは正解と間違いの差を広げる。ただし、損失が依存するのは差のみであるため、$y_w$ と $y_l$ の確率が両方とも下がっても、差が広がれば損失は下がる。

## 考察すること

- 対を使って学習すると、正解と間違い以外のactionの確率はどう動くのか
- 参照モデルとの比を取ることで、出力の確率のどこが保たれるのか
- どの間違いを対に選ぶかで、取り違えの減り方はどう変わるのか
- 正解と間違いの確率が両方とも下がるとき、出力には何が起きているのか

## 参考

- Direct Preference Optimization: Your Language Model is Secretly a Reward Model（Rafailov et al., 2023）
  - https://arxiv.org/abs/2305.18290
  - KLで制約した報酬の最大化から、DPOの損失を導く筋道と、PPOを使うRLHFとの比較
- Training language models to follow instructions with human feedback（Ouyang et al., 2022）
  - https://arxiv.org/abs/2203.02155
  - DPOが置き換えようとしている、報酬モデルと強化学習を使うRLHFの手順
- A General Theoretical Paradigm to Understand Learning from Human Preferences（Azar et al., 2023）
  - https://arxiv.org/abs/2310.12036
  - DPOとRLHFを1つの枠組みで捉える見方と、好まれる確率をどう変換するかが学習に与える影響
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。6.7節「RLHFとDPOの理論」、6.8節「DPOの実装」、付録E
  - Bradley-Terryモデルから、DPOの損失と最適解の導出、実装まで

## 結果

まだ試していない。
