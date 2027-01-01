# Guided decoding

## 概要

decodeのときに、JSONのschemaに合わないtokenを選べなくする。重みと入力は変えず、出力のtokenの選び方だけを変える。

## 目的

小さい公開モデルは、actionのJSONの形を崩すことがある。形が崩れた出力はパースできないので、選んだ要素が正しくても不正解になる。そこで、schemaに合うtokenだけを選ばせ、形の崩れをなくして正解率を上げる。

## 手順

1. actionのJSONの形を、schemaとしてvLLMに渡す
2. 使わない場合と、形が崩れた割合と正解率とTPOTを比べる
3. [SFT](../model/sft.md)の前と後のモデルで、同じ比較をする

## 仕組み

### 1つの誤りでJSON全体をパースできなくなる

まず、形が崩れる確率を見積もる。モデルは出力を1tokenずつ選ぶので、どこか1つでも形に合わないtokenを選ぶと、JSON全体をパースできなくなる。各位置で形に合わないtokenを選ぶ確率を $\epsilon$ とし、それが位置ごとに独立に起きるとすると、$n$ tokenの出力が最後まで形を保つ確率は次のようになる。

$$P(\text{形が正しい}) = (1 - \epsilon)^n$$

たとえば $\epsilon = 0.01$ で、actionのJSONが20tokenなら、$0.99^{20} \approx 0.82$ となり、約18%の出力をパースできない。annaiの出力は短いが、それでも1tokenごとの小さな誤りが積み重なる。

### 合わないtokenの確率を0にする

そこでGuided decodingは、各位置で、形に合うtokenだけを選べるようにする。schemaは、正規表現や文法を経て、状態を保持するautomatonに変換される。出力の途中の状態を $s_t$、その状態から続けてよいtokenの集合を $V(s_t)$ とすると、tokenを選ぶ前に、logit $z$ を次のように書き換える。

$$z'_v = \begin{cases} z_v & (v \in V(s_t)) \\ -\infty & (v \notin V(s_t)) \end{cases}$$

softmaxを通すと、$V(s_t)$ の外のtokenの確率は0になり、中のtokenだけで確率が再正規化される。したがって、どのtokenを選んでも、出力は最後までschemaに合う。また、schemaで `target` を入力に含まれる要素の番号だけに限れば、存在しない要素も選べなくなる。

ただし、$V(s_t)$ を求めるには、10万個前後ある語彙のtokenごとに、その位置の状態から続けてよいかを調べる必要がある。1つのtokenの文字列が、JSONの区切りをまたぐこともある。そのため実装では、状態ごとに続けてよいtokenを前もって調べておき、decodeのときは結果を参照するだけにする。

### 形が正しくても、選ぶ要素は正しくならない

一方、再正規化は、残ったtokenどうしの確率の比を変えない。たとえば `"target": ` の後で、モデルが誤った要素の `7` に0.6、正しい `12` に0.3の確率を付けていれば、制約の後も `7` の方が選ばれやすいままだ。次の図は、この位置で `}` と存在しない要素の `99` がschemaに合わない場合を示す。2つの確率は0になり、`7` と `12` の確率は2対1の比を保ったまま再正規化される。

<p align="center"><img src="images/guided-decoding.svg" alt="schemaに合わないtokenの確率を0にし、残りを同じ比のまま再正規化する"></p>

つまり、Guided decodingが直すのは形の誤りだけで、要素の選び間違いは残る。

さらに、再正規化は位置ごとに別々に行われる。そのため、出力全体の確率は、元の分布 $p_\theta(y \mid x)$ を形の正しい出力だけに限って再正規化したものとは一致しない。形に合わないtokenに多くの確率を付けていた位置では、元のモデルがあまり選ばない続きが選ばれることがある。

## 考察すること

- 形の崩れをなくしたとき、正解率の上がり幅は何で決まるのか
- 選べるtokenを制限すると、モデルが要素を選ぶ確率はどう歪むのか
- SFTで形を覚えたモデルに制約を足すと、正解率とTPOTは何によって変わるのか
- tokenの区切りとJSONの区切りが合わないとき、選べるtokenの集合はどう決まるのか

## 参考

- Efficient Guided Generation for Large Language Models（Willard et al., 2023）
  - https://arxiv.org/abs/2307.09702
  - 正規表現や文法による制約を、状態機械と語彙の索引で各位置に当てはめる方法
- XGrammar: Flexible and Efficient Structured Generation Engine for Large Language Models（Dong et al., 2024）
  - https://arxiv.org/abs/2411.15100
  - 文脈自由文法による制約で、続けてよいtokenを前もって調べる部分と、実行時に調べる部分の分け方
- Structured Outputs（vLLM）
  - https://docs.vllm.ai/en/stable/features/structured_outputs/
  - vLLMにJSONのschemaや正規表現を渡す方法と、使えるbackend
- ゼロから作るDeep Learning ❻ ―LLM編（斎藤康毅, 2026）
  - オライリー・ジャパン。3.2節「テキスト生成」
  - 確率から次のtokenを選ぶ仕組みと、温度やTop-kの働き
- AIエンジニアリング ―基盤モデルを用いたAIアプリケーション開発の基礎と実践（Huyen, 2025）
  - オライリー・ジャパン。2章「基盤モデルを理解する」
  - サンプリングと、構造化された出力を得る方法

## 結果

まだ試していない。
