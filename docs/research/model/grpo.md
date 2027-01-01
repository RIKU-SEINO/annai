# GRPO

## 概要

同じ入力からactionを複数サンプリングし、グループの平均より報酬が高かったactionの確率を上げる強化学習の手法だ。[SFT](sft.md)の後に使う。[報酬の設計](reward-design.md)と[PPO](ppo.md)は、GRPOの後に試す。

## 目的

SFTやDPOには、正解のactionが必要になる。しかし、ステップ数の多いタスクでは、1ステップごとの正解を用意しにくい。そこで、JSONの形が正しいか、正解の要素を選んだか、最後まで到達したかといった結果のみを報酬にし、モデル自身が試した結果から学習させる。

## 手順

1. 同じ画面と目的から、SFTしたモデルでactionを複数サンプリングする
2. JSONの形と選んだ要素で、各actionに報酬を付ける
3. GRPOで学習させ、SFTのみの場合と正解率を比べる
4. 報酬を「最後まで到達したか」に替え、[DAgger](dagger.md)で作った架空のサイトで試す

## 仕組み

### 良かったactionの確率を上げる

まず、正解を与えずに学習する方法を考える。入力 $x$ からaction $y$ をサンプリングし、報酬 $r(y)$ を得るとする。このとき、報酬の期待値を大きくする勾配は、次のように書ける（方策勾配）。

$$\nabla_\theta\, \mathbb{E}_{y \sim p_\theta}\left[r(y)\right] = \mathbb{E}_{y \sim p_\theta}\left[r(y)\,\nabla_\theta \log p_\theta(y \mid x)\right]$$

つまり、サンプリングしたactionの対数確率を、報酬で重みを付けて上げればよい。報酬が0か1の場合、これは報酬が1だったactionのみを正解としてSFTするのと同じ向きになる。

### 平均を引いて、ばらつきを減らす

ただし、この推定はばらつきが大きい。たとえば報酬がすべて正の場合、どのactionの確率も上げる向きの勾配になり、良し悪しの差は、サンプルどうしの打ち消し合いでしか表れない。そこで、報酬から基準を引く。基準がactionによらなければ、勾配の期待値は変わらず、ばらつきのみが減る。

GRPOは、この基準をグループの平均にする。同じ $x$ から $G$ 個のaction $y_1, \dots, y_G$ をサンプリングし、報酬をグループの中で標準化したものを、advantage $A_i$ とする。簡略化すると、勾配は次の形になる。

$$A_i = \frac{r_i - \bar r}{\sigma_r},\qquad \nabla_\theta J \approx \frac{1}{G}\sum_{i=1}^{G} A_i\, \nabla_\theta \log p_\theta(y_i \mid x)$$

$r_i$ は $i$ 番目のactionの報酬、$\bar r$ と $\sigma_r$ はグループの中の報酬の平均と標準偏差だ。$A_i$ は、そのactionが同じ入力のほかのactionと比べてどの程度良かったかを表し、平均より良ければ正、悪ければ負になる。勾配の式は、方策勾配の $r(y)$ を $A_i$ に置き換え、$G$ 個の平均で期待値を近似したものだ。

なお、グループの平均は $y_i$ 自身の報酬も含むので、厳密には、基準がactionによらないという条件を満たさない。

たとえば $G = 4$ で、要素12を選んだ2つが正解（報酬1）、要素15を選んだ2つが不正解（報酬0）の場合、$\bar r = 0.5$、$\sigma_r = 0.5$ で、advantageは $+1, +1, -1, -1$ になる。要素12の確率が上がり、要素15の確率が下がる。一方、4つとも正解か、4つとも不正解の場合、advantageはすべて0になり、その入力からは重みが更新されない。

<p align="center"><img src="images/grpo.svg" alt="報酬が分かれた入力ではadvantageが正と負に分かれ、4つとも正解の入力ではすべて0になる図"></p>

### 過剰な更新を防ぐ

ここまでの式は簡略化した形で、実際のGRPOには、さらに2つの項がある。

1つは、PPOと同じ比のクリップだ。サンプリングに使った古いモデルとの確率の比を取り、比が $[1-\epsilon, 1+\epsilon]$ の外に出る向きには勾配が0になるようにする。そのため、同じサンプルで何回か更新しても、確率が一度に大きく変わらない。もう1つは、参照モデル（SFTしたモデル）とのKLの項で、目的関数から $\beta$ を掛けて引く。そのため、報酬に関係しない部分、たとえばJSONの書き方が、SFTしたモデルから崩れにくい。

元の論文では、比とクリップとKLをtokenごとに取り、出力の長さで平均する。$y_{i,t}$ を $y_i$ の $t$ 番目のtoken、$|y_i|$ を $y_i$ のtoken数として、目的関数は次の形になる。

$$J(\theta) = \frac{1}{G}\sum_{i=1}^{G}\frac{1}{|y_i|}\sum_{t=1}^{|y_i|}\left[\min\left(\rho_{i,t} A_i,\ \mathrm{clip}(\rho_{i,t}, 1-\epsilon, 1+\epsilon)\,A_i\right) - \beta\,\mathrm{KL}_{i,t}\right],\qquad \rho_{i,t} = \frac{p_\theta(y_{i,t} \mid x, y_{i,\lt t})}{p_{\theta_{\text{old}}}(y_{i,t} \mid x, y_{i,\lt t})}$$

$\mathrm{KL}_{i,t}$ は、その位置での参照モデルとのKLだ。同じ $A_i$ が、$y_i$ のすべてのtokenに掛かることが読める。

### 価値関数の代わりにグループを使う

このように、GRPOは、PPOから価値関数を取り除き、その役割をグループの平均に任せた形だ。PPOでは、報酬の期待値を別のモデルで予測し、基準にする。GRPOは、その予測モデルを使わないので、GPUメモリと学習の計算量が減る。

その代わり、1つの出力には1つのadvantageしか付かない。ステップ数の多いタスクを最後の結果で評価すると、途中のどのステップが良かったかは区別できない。この点を補うのが、報酬の設計とPPOだ。

## 考察すること

- SFTしたモデルがほとんど出力しないactionの確率は、GRPOの学習でどう変わるのか
- グループの大きさを変えると、勾配のばらつきはどう変わるのか
- クリップとKLの項は、出力の確率の変化をそれぞれどう制限しているのか
- 報酬が測っていることと本来の目標との差は、出力にどう現れるのか

## 参考

- DeepSeekMath: Pushing the Limits of Mathematical Reasoning in Open Language Models（Shao et al., 2024）
  - https://arxiv.org/abs/2402.03300
  - GRPOの目的関数の全体と、PPOから価値関数を取り除いた理由、SFTやDPOとGRPOを1つの枠組みで比べる見方
- Back to Basics: Revisiting REINFORCE Style Optimization for Learning from Human Feedback in LLMs（Ahmadian et al., 2024）
  - https://arxiv.org/abs/2402.14740
  - 言語モデルの強化学習で、PPOの工夫のうちどれが必要なのかの検討と、ほかのサンプルの報酬を基準にする方法
- Proximal Policy Optimization Algorithms（Schulman et al., 2017）
  - https://arxiv.org/abs/1707.06347
  - GRPOが受け継いでいる、比のクリップの考え方
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。3.5〜3.9節（強化学習と言語モデル、方策勾配法、ベースライン、オフポリシーとクリッピング、GRPO）、付録C
  - 言語モデルを方策として扱う対応関係から、GRPOの実装まで

## 結果

まだ試していない。
