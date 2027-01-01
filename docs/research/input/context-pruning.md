# Context pruning

## 概要

小さいencoderで、目的と画面の各要素の関連度を計算し、上位 $k$ 件の要素だけをLLMに渡す。重みは変えず、LLMに渡す入力だけを短くする。

## 目的

画面の構造には、目的に関係のない要素も多く含まれ、入力は数千〜1万token程度になる。入力が長いほどTTFTは伸び、LLMが正解の要素を見落とすこともある。そこで、目的に関係のありそうな要素だけを渡し、TTFTを短くして、正解率を上げる。

## 手順

1. 小さいencoderで、目的と各要素の関連度を計算し、上位 $k$ 件だけを渡す
2. $k$ を変え、正解の要素が残る割合（Recall@k）とLLMの正解率とTTFTを測る
3. 件数を変えずに正解の位置だけを動かす場合と、位置を変えずに件数だけを増やす場合を比べる

## 仕組み

### 入力の長さとTTFT

まず、入力の長さが何に影響するかを確認する。LLMは、最初のtokenを生成する前に、入力のtokenをすべて処理する（prefill）。重みの数を $N$、入力のtoken数を $n$ とすると、prefillで重みを掛ける計算量はおおよそ次のようになる。

$$C_{\text{prefill}} \approx 2Nn$$

これに、$n^2$ に比例するattentionの計算が加わる。したがって、TTFTは入力のtoken数とともに伸びる。たとえば、画面に要素が300個あり、1個が平均30tokenなら、画面の構造だけで約9,000tokenになる。上位30件に絞れば約900tokenになり、prefillで処理する量は約10分の1になる。

### 関連度で並べる

そこで、どの要素を残すかを決める必要がある。Context pruningでは、目的 $q$ と各要素 $e_i$ を、小さいencoder $E$ でそれぞれベクトルにし、cosine類似度を関連度 $s_i$ とする。

$$s_i = \frac{E(q) \cdot E(e_i)}{\lVert E(q) \rVert \, \lVert E(e_i) \rVert}$$

そして $s_i$ の大きい順に $k$ 件を残し、その $k$ 件だけをLLMに渡す。つまり、encoderで絞り込み、LLMで選ぶ2段の構成になる。

次の図は、目的が「送付先を変更したい」で、$k = 3$ のときの例だ。要素を関連度の大きい順に並べ、破線より上の要素だけをLLMに渡す。

<p align="center"><img src="images/context-pruning.svg" alt="要素を関連度の大きい順に並べ、上位k件だけをLLMに渡す"></p>

encoderはtokenを生成せず、ベクトルを1つ出力するだけなので、LLMより小さく速い。たとえば「送付先を変更したい」という目的なら、`*[5]<button >送付先を変更 />` の関連度は高く、フッターのリンクの関連度は低くなると期待できる。ただし、`*[0]<a  />` のようにテキストを含まない要素は、関連度を正しく計算できない。

### 正解率の上限

一方、絞り込みで正解の要素が除かれると、LLMはその要素を選べない。正解の要素が上位 $k$ 件に残る確率を $\mathrm{Recall@}k$ とすると、要素を選ぶactionの正解率は次のように分けられる。

$$\mathrm{Acc} = \mathrm{Recall@}k \times P(\text{正解} \mid \text{正解が残った})$$

右の因子は1以下なので、全体の正解率は $\mathrm{Recall@}k$ を超えられない。

$$\mathrm{Acc} \le \mathrm{Recall@}k$$

たとえば $\mathrm{Recall@}30 = 0.9$ なら、正解が残ったときにLLMが必ず正しく選んでも、正解率は90%が上限になる。

### 短くすると正解率は上がるのか

したがって、Context pruningで正解率が上がるのは、$P(\text{正解} \mid \text{正解が残った})$ の上がり方が、$\mathrm{Recall@}k$ の下がり方を上回るときだけだ。$k$ を小さくすると入力は短くなるが、$\mathrm{Recall@}k$ は下がる。$k$ を大きくすると $\mathrm{Recall@}k$ は1に近づくが、入力は長いままになる。

ただし、入力を短くすれば条件付きの正解率が上がるとは限らない。長い入力の中で、関係する情報の位置によって正解率が変わるモデルは報告されているが、どのモデルでもどの入力でも起きるわけではない。件数と位置を分けて測るのは、このためだ。

## 考察すること

- 関連度が高い要素が正解でないのは、どんなときで、なぜか
- 長い入力の中で正解の要素を見落とすのは、なぜか
- 要素を1つのベクトルにまとめるとき、何が失われるのか
- 除いた要素がないと、残った要素の意味が分からなくなるのは、どんなときか

## 参考

- Mind2Web: Towards a Generalist Agent for the Web（Deng et al., 2023）
  - https://arxiv.org/abs/2306.06070
  - 小さい言語モデルで要素を絞り込み、その中からLLMに選ばせる2段の構成と、その評価
- Lost in the Middle: How Language Models Use Long Contexts（Liu et al., 2023）
  - https://arxiv.org/abs/2307.03172
  - 長い入力の中で、関係する情報の位置と件数を変えたときの正解率の測り方
- Sentence-BERT: Sentence Embeddings using Siamese BERT-Networks（Reimers and Gurevych, 2019）
  - https://arxiv.org/abs/1908.10084
  - 文をベクトルにするencoderの作り方と、cosine類似度で比べる方法
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。2.1〜2.3節（Attentionの基本原理、数式と実装、スケーリング）
  - attentionが、入力のどこに大きい重みを付けるかを決める仕組み

## 結果

まだ試していない。
