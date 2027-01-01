# Multi-LoRA serving

## 概要

1つの元のモデルに、複数の[LoRA](../model/lora.md)を付けてロードし、リクエストごとに使うLoRAを選ぶ。差分を重みに足し込まず、計算のときに足す。

## 目的

SFT、DPO、GRPOで作ったモデルを比べるには、それぞれを推論サーバーにロードする必要がある。モデルごとにGPUを用意すると、比べる数に比例して費用がかかる。そこで、元のモデルを共有し、1つのGPUで複数のLoRAを同時に動かして、費用を下げる。

## 手順

1. 1つの元のモデルに、学習で作ったLoRAをすべてロードする
2. リクエストごとにLoRAを指定し、同じ評価を実行して比べる
3. LoRAの数を増やし、GPUメモリとTPOTの変化を測る

## 仕組み

### 別々にロードすると、同じ重みを重複して保持する

まず、LoRAごとに差分を重みに足し込み、別々にロードする場合を考える。重みが使うメモリを $M_w$ とすると、$K$ 個のモデルで $K M_w$ になる。重みが30億個の場合はbf16で $M_w = 6$GBであるため、4つのモデルで24GBになる。しかし、4つのモデルの違いは差分のみだ。LoRAを付ける行列を $d \times d$ とみなすと、1つのLoRAの大きさは次のようになる。

$$M_{\text{LoRA}} = n_{\text{layer}} \times n_{\text{mat}} \times 2dr \times b$$

$n_{\text{mat}}$ は1層あたりのLoRAを付ける行列の数で、$2dr$ は $A$ と $B$ の要素の数、$b$ は1個のbyte数だ。$d = 2048$、$r = 16$ の場合、$2dr$ は約6.6万個になる。36層の、それぞれ4つの行列に付けても約940万個で、bf16で約19MBにとどまる。つまり、メモリの大半は同じ重みの繰り返しになる。

### 足し込まずに、計算のときに足す

そこで、元の重み $W$ は1つのみ保持し、計算のときに、リクエストごとのLoRAの差分を足す。batchの $i$ 番目のリクエストの入力を $x_i$、そのリクエストが使うLoRAの番号を $k(i)$ とすると、出力は次のようになる。

$$y_i = Wx_i + \frac{\alpha}{r} B_{k(i)} \left(A_{k(i)} x_i\right)$$

第1項の $Wx_i$ は、どのリクエストにおいても同じ $W$ を使う。そのため、違うLoRAを使うリクエストどうしであっても、第1項は1つのbatchにまとめて計算できる。$k(i)$ によって変わるのは、第2項のみになる。先に $A_{k(i)}$ を掛けると、$r$ 次元の小さいベクトルを経るので、第2項の計算は少なく済む。

メモリは $M_w + K M_{\text{LoRA}}$ になり、上の例の4つの場合、6GBに約76MBを足すのみで済む。
次の図は、4つのモデルをロードするときのGPUメモリを比べる。左のように足し込んで別々にロードすると、同じ重みを4回保持する。一方、右のように元の重みを共有すれば、増えるのは小さいLoRAの分のみになる。

<p align="center"><img src="images/multi-lora-serving.svg" alt="LoRAを足し込んで別々にロードすると24GBになり、元の重みを共有すると6GBに約76MBを足すのみで済む"></p>

### 足す計算は小さいが、コストはかかる

第2項の計算の回数は、第1項と比べると $2r/d$ 倍で、$d = 2048$、$r = 16$ の場合は約1.6%だ。ただし、batchの中でリクエストごとに違う小さい行列を掛けるので、1つの大きな行列の掛け算にまとめられず、GPUの効率は下がる。この計算をまとめて実行するための専用のkernelがある。

また、GPUに同時にロードできるLoRAの数には上限がある。それを超えるLoRAを使うリクエストが到着すると、CPUのメモリから再ロードする時間がかかる。

### LoRAが違えば、KV cacheは共有できない

さらに、LoRAは各層の出力を変えるので、同じ入力であっても、LoRAが違えばKV cacheも違う。そのため、vLLMは、LoRAの識別子もKV cacheのblockのhashに含める。つまり、同じsystem promptであっても、LoRAごとに別々に[Prefix caching](prefix-caching.md)される。

## 考察すること

- ロードするLoRAの数を増やすと、TPOTとGPUメモリは何によって変わるのか
- 違うLoRAのリクエストを同じbatchに含めると、スループットは何によって下がるのか
- LoRAごとにKV cacheが分かれると、Prefix cachingで縮むTTFTはどう変わるのか

## 参考

- S-LoRA: Serving Thousands of Concurrent LoRA Adapters（Sheng et al., 2023）
  - https://arxiv.org/abs/2311.03285
  - 多数のLoRAを、GPUとCPUのメモリの間でスワップしながら動かす方法
- Punica: Multi-Tenant LoRA Serving（Chen et al., 2023）
  - https://arxiv.org/abs/2310.18547
  - 違うLoRAのリクエストを1つのbatchで計算するkernelの作り方
- LoRA Adapters（vLLM）
  - https://docs.vllm.ai/en/stable/features/lora/
  - vLLMでLoRAをロードし、リクエストごとに選ぶ方法

## 結果

まだ試していない。
