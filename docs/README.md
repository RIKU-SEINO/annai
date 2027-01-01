# ドキュメント

| ディレクトリ | 決めること |
|---|---|
| [project/](project/README.md) | 何のために、何を目指すか（背景、ゴール、ロードマップ） |
| [design/](design/README.md) | 何を、どう作るか |
| [research/](research/README.md) | LLMの学習と推論の手法を、annaiのaction予測で試して比べる |
| [guidelines/](guidelines/) | コードと文書をどう書くか（[書き方](guidelines/writing.md)、[用語](guidelines/common.md)、[開発環境](guidelines/development.md)、[バックエンド](guidelines/backend/README.md)、[フロントエンド](guidelines/frontend/README.md)） |

## 置き場所の基準

`backend/`と`frontend/`には、片方にのみ関わるものを置く。直下には、両方で1つのもの（APIの契約、データの扱い、用語）のみを置く。1つの話題を、共通の部分と片方の部分に分けて置かない。同じルールが両方にあっても、読む文書を増やさないことを優先する。

## 読むときの前提

どの文書も、実装しながら変える暫定の内容で、確定したものではない。

- 従う前提で使う。合わない場面に気づいた場合は、進める前に指摘する
- 書いてあることより、よい方法が見つかった場合は、提案して文書を直す
- コードや実験の結果と一致しないときは、どちらが正しいかを確認し、古い方を直す
- 書いていないことは、決まっていないこと。推測で埋めず、決めてから書く
