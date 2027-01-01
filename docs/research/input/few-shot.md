# Few-shot（ICL）

## 概要

似た画面での成功例を、画面の構造とタスクの前に並べてLLMに渡す。重みは変えず、入力の中の例だけで出力を変える（in-context learning）。重みを変える[SFT](../model/sft.md)と対になる手法だ。

## 目的

外部LLMや公開モデルは、annaiのJSONの形や要素の選び方を、例なしでは知らない。SFTで教えることもできるが、データを作り、学習させる手間がかかる。そこで、学習をせずに例を並べるだけで、正解率がどこまで上がるかを確かめる。

## 手順

1. 架空のサイトでの成功例を保存し、今の画面とタスクに似たものを埋め込みで検索する
2. 例の件数を0、1、3、5と変え、正解率とTTFTを比べる
3. 似た例を選ぶ場合と、無作為に選ぶ場合を比べる

## 仕組み

### 例を入力に並べる

まず、モデルが出すものは、SFTと同じく入力を条件にした確率だ。Few-shotでは、入力 $x$（画面の構造とタスク）の前に、$m$ 個の成功例 $(x_j, y_j)$ を並べる。

$$p_\theta(y \mid x_1, y_1, \dots, x_m, y_m, x)$$

重み $\theta$ は変わらない。変わるのは条件の部分だけで、モデルはattentionで例のtokenも読みながら、次のtokenの確率を出す。たとえば、例の出力がすべて `{"type": "click", "target": 12}` の形なら、今の画面でも同じ形の出力が出やすくなる。

### 似た例を選ぶ

そこで、どの例を並べるかが問題になる。保存した成功例が多くても、入力に入れられるのは数個だ。そのため、今の画面とタスク $x$ と、各例の $x_j$ を埋め込みのベクトルにし、cosine類似度の高い順に $m$ 個を選ぶ。

$$j^* = \operatorname*{arg\,max}_j \frac{E(x) \cdot E(x_j)}{\lVert E(x) \rVert \, \lVert E(x_j) \rVert}$$

たとえば、今のタスクが「送付先を変更したい」なら、別の架空のサイトで住所を変更した例が選ばれると期待できる。

### 入力が長くなる

一方、例を足すと入力は長くなる。例にも画面の構造が入るので、1個の例は数千tokenになる。今の入力を $n_0$ token、1個の例を $n_{\text{ex}}$ tokenとすると、入力のtoken数は次のようになる。

$$n = n_0 + m \cdot n_{\text{ex}}$$

たとえば $n_0 = 6{,}000$、$n_{\text{ex}} = 6{,}000$ で $m = 3$ なら、入力は24,000tokenになり、例なしの4倍になる。次の図のように、例はそれぞれ画面の構造 $x_j$ と短い出力 $y_j$ の組なので、増える分のほとんどは $x_j$ が占める。

<p align="center"><img src="images/few-shot.svg" alt="例を3個並べると、入力の列が例なしの4倍に伸びる"></p>

prefillで読む量もそれだけ増えるので、TTFTは予測のたびに伸びる。

### SFTとの費用の違い

したがって、Few-shotとSFTでは、費用のかかり方が違う。入力1tokenあたりの単価を $c$ として、$R$ 回予測するときの入力の費用を比べる。ここでは簡単のため、どちらも同じ単価で読むとする。

<div align="center">

| 手法 | 一度だけかかる費用 | 予測ごとにかかる費用 |
|---|---|---|
| Few-shot | かからない | $c\,(n_0 + m \cdot n_{\text{ex}})$ |
| SFT | 学習の費用 $C_{\text{train}}$ がかかる | $c\,n_0$ |

</div>

差は予測ごとに $c\,m\,n_{\text{ex}}$ ずつ開くので、次の回数を超えると、SFTのほうが安くなる。

$$R^* = \frac{C_{\text{train}}}{c\,m\,n_{\text{ex}}}$$

つまり、Few-shotは学習なしですぐ試せる代わりに、例の分の費用と待ち時間を毎回払い続ける。

## 考察すること

- 重みが同じまま、例を並べると出力の確率が変わるのは、なぜか
- 例の中で出力を変えているのはどの情報で、なぜその情報が効くのか
- 例の選び方は正解率にどう効き、それはなぜか
- 例の件数を増やすと正解率はどう変わり、それはなぜか

## 参考

- Language Models are Few-Shot Learners（Brown et al., 2020）
  - https://arxiv.org/abs/2005.14165
  - 重みを変えずに、入力に例を並べるだけでタスクを解かせる設定と、その評価
- What Makes Good In-Context Examples for GPT-3?（Liu et al., 2021）
  - https://arxiv.org/abs/2101.06804
  - 入力に似た例を、埋め込みで検索して選ぶ方法と、無作為に選ぶ場合との比べ方
- Rethinking the Role of Demonstrations: What Makes In-Context Learning Work?（Min et al., 2022）
  - https://arxiv.org/abs/2202.12837
  - 例の入力と出力の対応や形を崩して、例のどの部分が効いているかを調べる方法
- Few-Shot Parameter-Efficient Fine-Tuning is Better and Cheaper than In-Context Learning（Liu et al., 2022）
  - https://arxiv.org/abs/2205.05638
  - in-context learningと少ないデータでの学習を、正解率と計算量で比べる方法
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。5章「プロンプトエンジニアリング」
  - 例をpromptに入れる、コンテキスト内学習の使い方

## 結果

まだ試していない。
