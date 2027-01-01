# Multi-LoRA serving

## 概要

1つの元のモデルに、複数の[LoRA](../model/lora.md)を付けて載せ、リクエストごとに使うLoRAを選ぶ。差分を重みに足し込まず、計算のときに足す。

## 目的

SFT、DPO、GRPOで作ったモデルを比べるには、それぞれを推論サーバーに載せる必要がある。モデルごとにGPUを用意すると、比べる数だけ費用がかかる。そこで、元のモデルを共有し、1つのGPUで複数のLoRAを同時に動かして、費用を下げる。

## 手順

1. 1つの元のモデルに、学習で作ったLoRAをすべて載せる
2. リクエストごとにLoRAを指定し、同じ評価を流して比べる
3. LoRAの数を増やし、GPUメモリとTPOTの変化を測る

## 仕組み

### 別々に載せると、同じ重みを何度も持つ

まず、LoRAごとに差分を重みに足し込み、別々に載せる場合を考える。重みが使うメモリを $M_w$ とすると、$K$ 個のモデルで $K M_w$ になる。重みが30億個ならbf16で $M_w = 6$GBなので、4つのモデルで24GBになる。しかし、4つのモデルの違いは差分だけだ。LoRAを付ける行列を $d \times d$ とみなすと、1つのLoRAの大きさは次のようになる。

$$M_{\text{LoRA}} = n_{\text{layer}} \times n_{\text{mat}} \times 2dr \times b$$

$n_{\text{mat}}$ は1層あたりのLoRAを付ける行列の数で、$2dr$ は $A$ と $B$ の要素の数、$b$ は1個のbyte数だ。$d = 2048$、$r = 16$ なら、$2dr$ は約6.6万個になる。36層の、それぞれ4つの行列に付けても約940万個で、bf16で約19MBにとどまる。つまり、メモリの大半は同じ重みの繰り返しになる。

### 足し込まずに、計算のときに足す

そこで、元の重み $W$ は1つだけ持ち、計算のときに、リクエストごとのLoRAの差分を足す。batchの $i$ 番目のリクエストの入力を $x_i$、そのリクエストが使うLoRAの番号を $k(i)$ とすると、出力は次のようになる。

$$y_i = Wx_i + \frac{\alpha}{r} B_{k(i)} \left(A_{k(i)} x_i\right)$$

第1項の $Wx_i$ は、どのリクエストでも同じ $W$ を使う。そのため、違うLoRAを使うリクエストどうしでも、第1項は1つのbatchにまとめて計算できる。$k(i)$ によって変わるのは、第2項だけになる。先に $A_{k(i)}$ を掛けると、$r$ 次元の小さいベクトルを経るので、第2項の計算は少なく済む。

メモリは $M_w + K M_{\text{LoRA}}$ になり、上の例の4つなら、6GBに約76MBを足すだけで済む。
次の図は、4つのモデルを載せるときのGPUメモリを比べる。左のように足し込んで別々に載せると、同じ重みを4回持つ。一方、右のように元の重みを共有すれば、増えるのは小さいLoRAの分だけになる。

<p align="center"><img src="images/multi-lora-serving.svg" alt="LoRAを足し込んで別々に載せると24GBになり、元の重みを共有すると6GBに約76MBを足すだけで済む"></p>

### 足す計算は小さいが、ただではない

第2項の計算の回数は、第1項と比べると $2r/d$ 倍で、$d = 2048$、$r = 16$ なら約1.6%だ。ただし、batchの中でリクエストごとに違う小さい行列を掛けるので、1つの大きな行列の掛け算にまとめられず、GPUの効率は下がる。この計算をまとめて行うための専用のkernelがある。

また、GPUに同時に置けるLoRAの数には上限がある。それを超えるLoRAを使うリクエストが来ると、CPUのメモリから読み込み直す時間がかかる。

### LoRAが違えば、KV cacheは共有できない

さらに、LoRAは各層の出力を変えるので、同じ入力でも、LoRAが違えばKV cacheも違う。そのため、vLLMは、LoRAの識別子もKV cacheのblockのhashに含める。つまり、同じsystem promptでも、LoRAごとに別々に[Prefix caching](prefix-caching.md)される。

## 考察すること

- 載せるLoRAの数を増やすと、TPOTとGPUメモリは何によって変わるのか
- 違うLoRAのリクエストを同じbatchに入れると、スループットは何によって下がるのか
- LoRAごとにKV cacheが分かれると、Prefix cachingで縮むTTFTはどう変わるのか

## 参考

- S-LoRA: Serving Thousands of Concurrent LoRA Adapters（Sheng et al., 2023）
  - https://arxiv.org/abs/2311.03285
  - 多数のLoRAを、GPUとCPUのメモリの間で出し入れしながら動かす方法
- Punica: Multi-Tenant LoRA Serving（Chen et al., 2023）
  - https://arxiv.org/abs/2310.18547
  - 違うLoRAのリクエストを1つのbatchで計算するkernelの作り方
- LoRA Adapters（vLLM）
  - https://docs.vllm.ai/en/stable/features/lora/
  - vLLMでLoRAを載せ、リクエストごとに選ぶ方法

## 結果

まだ試していない。
