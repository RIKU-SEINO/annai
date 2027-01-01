# VLM

## 概要

画面の構造の代わりに、またはそれに足して、要素の番号を重ねたスクリーンショットをLLMに渡す。画像をpatchに分けてtokenにし、テキストのtokenと一緒に処理させる。

## 目的

画面の構造では、意味が分からない要素がある。page-agentは`<img>`の`alt`を出力しないので、ロゴの画像のみのリンクは`*[0]<a  />`になり、アイコンのみのボタンも何のボタンか分からない。そこで、スクリーンショットも渡し、見た目から要素の意味を読み取れるようにして、正解率を上げる。

ただし、スクリーンショットには入力欄の値も含まれる。そのため、架空のページと、ログインせずに閲覧できる実在のページのみで試す（[privacy.md](../../design/privacy.md)）。

## 手順

1. 評価データのページで、要素の番号を重ねたスクリーンショットを作る
2. 構造のみ、画像のみ、両方の3通りで、正解率と入力のtoken数とTTFTを比べる
3. 画像の解像度を変え、小さい文字を読み取れなくなる解像度を探す

## 仕組み

### 画像をpatchに分ける

まず、LLMはtokenの列しか処理できないので、画像もtokenの列にする必要がある。そこで、高さ $H$、幅 $W$ の画像を、1辺 $p$ ピクセルの正方形（patch）に区切る。patchの数は次のようになる。

$$n_{\text{img}} = \left\lceil \frac{H}{p} \right\rceil \times \left\lceil \frac{W}{p} \right\rceil$$

各patchは、$p \times p$ ピクセルのRGBの値を並べた $3p^2$ 次元のベクトルになる。これを行列 $W_E$ で、LLMのtokenと同じ $d$ 次元に射影する。

$$z_i = W_E\, \mathrm{vec}(\text{patch}_i) + e_i^{\text{pos}}$$

$e_i^{\text{pos}}$ は、patchの位置を表すベクトルだ。こうして作った $z_i$ を、テキストのtokenと同じ列に並べ、attentionで一緒に処理する。実際には、encoderで変換してから射影することが多いが、1patchが1tokenになる点は同じだ。

次の図は、スクリーンショットをpatchに区切り、画像のtokenとテキストのtokenを1つの列に並べる様子を示す。

<p align="center"><img src="images/vlm.svg" alt="スクリーンショットをpatchに区切り、画像のtokenをテキストのtokenと同じ列に並べる"></p>

### 解像度とtoken数

したがって、token数は解像度で決まる。1280×800の画像を、1辺28ピクセルのpatchで区切ると、次のようになる。

$$\left\lceil \frac{800}{28} \right\rceil \times \left\lceil \frac{1280}{28} \right\rceil = 29 \times 46 = 1{,}334$$

画像の縦と横を $s$ 倍にすると、token数はおおよそ $s^2$ 倍になる。

<div align="center">

| 解像度 | patchの数 | 1,334個との比 |
|---|---|---|
| 640×400 | $15 \times 23 = 345$ | 約4分の1になる |
| 1280×800 | $29 \times 46 = 1{,}334$ | 基準になる |
| 2560×1600 | $58 \times 92 = 5{,}336$ | 約4倍になる |

</div>

一方、解像度を下げると、1つのpatchに含まれる文字が増える。たとえば高さ12ピクセルの文字は、画像を半分にすると6ピクセルになり、28ピクセルのpatchの中で、ほかの文字と区別しにくくなる。

### 番号で画像と出力を結び付ける

ただし、画像のみでは、LLMには要素を指定する方法がない。annaiの出力は `{"type": "click", "target": 12}` のように、要素の番号で要素を指定する。そこで、スクリーンショットの各要素に、page-agentと同じ番号を重ねて描く。こうすると、LLMは画像の中で番号12が付いたアイコンを認識し、その番号をテキストのtokenとして出力できる。

たとえば、画面の構造では`*[0]<a  />`としか分からないリンクも、画像ではロゴの上に番号0が重なって見える。構造と画像の両方を渡せば、番号を通じて、構造の要素と画像の中の見た目が対応する。その代わり、入力のtoken数は、構造の分に $n_{\text{img}}$ が加わる。

## 考察すること

- 画像のtokenとテキストのtokenは、同じattentionの中で、どう対応付けられるのか
- アイコンのみのボタンの意味を、モデルはpatchのどんな特徴から読み取るのか
- 番号を重ねると、画像の中の要素を番号のtokenで指定できるようになるのは、なぜか
- 解像度を下げたとき、1つのpatchに含まれる情報はどう変わり、何が読み取れなくなるのか

## 参考

- An Image is Worth 16x16 Words: Transformers for Image Recognition at Scale（Dosovitskiy et al., 2020）
  - https://arxiv.org/abs/2010.11929
  - 画像をpatchに分けてtokenとして扱い、Transformerで処理する仕組み
- Set-of-Mark Prompting Unleashes Extraordinary Visual Grounding in GPT-4V（Yang et al., 2023）
  - https://arxiv.org/abs/2310.11441
  - 画像の領域に番号などを重ねて、モデルに位置を指させる方法
- GPT-4V(ision) is a Generalist Web Agent, if Grounded（Zheng et al., 2024）
  - https://arxiv.org/abs/2401.01614
  - スクリーンショットを入力とするモデルに、Webページの要素を選ばせるときの構成と、その評価

## 結果

まだ試していない。
