# LLMまわりの研究

annaiのaction予測を題材に、LLMの学習と推論の手法を試して比べる。action予測は、画面の構造とタスクから、次に押す要素や入力する内容を1つ決める処理で、annaiはこれを用事が終わるまで繰り返す。

効かなかった手法も、理由と一緒に残す。本番の構成は変えず、本番に入れるかは比べた結果で決める。

## 比べ方

どの手法も、次の3つのどれかを良くするために行う。

- **正解率**：正しいactionを選んだ割合
- **待ち時間**：1回の予測にかかる時間。最初のtokenが出るまで（TTFT）と、その後の1tokenごとの時間（TPOT）に分けて測る
- **費用**：1回の予測にかかる金額

$$\text{待ち時間} \approx \mathrm{TTFT} + (\text{出力のtoken数} - 1) \times \mathrm{TPOT}$$

1個目のtokenはTTFTに含まれるので、TPOTを掛けるのは2個目からになる。

比べる相手は、今の外部LLMと、学習していない公開モデルの2つ。条件は次のようにそろえる。

- 学習に使っていないサイトの問題で測る
- 同じ条件で3回以上測り、ぶれの幅も出す。50問で正解率が80%前後なら、10ポイント程度の差は偶然でも起きる
- 出力のtoken数には、外部LLMの思考のtokenも含める
- 評価と学習には、架空のページと、ログインせずに見られる実在のページだけを使う（[privacy.md](../design/privacy.md)）

## 手法の関係

- **学習なしで試せる**：入力と出力の改善のすべてと、Multi-LoRA serving以外のインフラの改善
- **SFTの後に試す**：DAgger、DPO、GRPO、量子化、Multi-LoRA serving
- **GRPOの後に試す**：報酬の設計、PPO
- **大きい公開モデルが要る**：知識蒸留、Tensor parallelism

## 手法の一覧

| 分類 | 変えるもの | 手法 |
|---|---|---|
| [input/](input/) | LLMに渡す入力 | [Context pruning](input/context-pruning.md)、[Few-shot（ICL）](input/few-shot.md)、[VLM](input/vlm.md) |
| [model/](model/) | 重み | [SFT](model/sft.md)、[LoRA](model/lora.md)、[DAgger](model/dagger.md)、[DPO](model/dpo.md)、[GRPO](model/grpo.md)、[報酬の設計](model/reward-design.md)、[PPO](model/ppo.md)、[知識蒸留](model/distillation.md)、[量子化](model/quantization.md) |
| [output/](output/) | 出力のtokenの選び方 | [Guided decoding](output/guided-decoding.md) |
| [infrastructure/](infrastructure/) | 推論サーバーの動かし方 | [Continuous batching](infrastructure/continuous-batching.md)、[Prefix caching](infrastructure/prefix-caching.md)、[Speculative decoding](infrastructure/speculative-decoding.md)、[Prefill / decodeの分離](infrastructure/pd-disaggregation.md)、[Tensor parallelism](infrastructure/tensor-parallelism.md)、[Multi-LoRA serving](infrastructure/multi-lora-serving.md)、[Prefix-aware routing](infrastructure/prefix-aware-routing.md)、[Scale to zero](infrastructure/scale-to-zero.md) |

## 共通して考察すること

どの手法でも、次の問いを考える。手法ごとの文書には、その手法に特有の問いだけを書く。

- 正解率は、モデルの何を測っていて、何を測っていないのか
- モデルが出す確率は、何を表しているのか
- 手法は、モデルのどこを変えたのか
- 手法によって、モデルは元からどれだけ離れ、何を失うのか
- 上がった正解率は、何によってもたらされたのか
- 正解率の上限は、何で決まるのか
- 学習は、なぜ不安定になるのか

## 各手法の書き方

1つの手法を1ファイルにし、次の順に書く。

| 項目 | 書くこと |
|---|---|
| 概要 | 何をする手法かを書く |
| 目的 | annaiの何を良くするためにやるのかを書く |
| 手順 | annaiで試す手順を、順番に書く |
| 仕組み | なぜ効くのかを、1つの流れで書く。理解を助けるなら式を使う。言葉だけで簡単に分かるところと、式が理解を助けないところには使わない。構成や処理の順番は、構成図やシーケンス図で示す |
| 考察すること | その手法で考える、本質的な問いだけを書く。どの手法にも通じる問いは、共通して考察することに書く |
| 参考 | 仕組みや考察の理解を助ける論文、本、公式の文書を、要る分だけ挙げる。タイトルの下の1段深い箇条書きに、URL（本なら出版社と年、関係する章）と学べることを書く |
| 結果 | 試した後に書き足す |
