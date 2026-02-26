# psdcompose

PSDファイルのレイヤーを選択して PNG に合成するCLIツール。[PSDTool](https://oov.github.io/psdtool/) のレイヤー命名規則に対応。

## インストール

```bash
go install github.com/motemen/psdcompose@latest
```

## 使い方

### TUIモード

```bash
psdcompose <file.psd>
```

インタラクティブなTUIが起動し、レイヤーツリーを操作しながらリアルタイムプレビュー（Kitty グラフィクスプロトコル対応ターミナル）で確認できます。

**キー操作:**

| キー | 動作 |
|------|------|
| `j` / `k` / `↑` / `↓` | カーソル移動 |
| `PgUp` / `PgDn` | ページ移動 |
| `←` / `h` | フォルダを閉じる |
| `→` / `l` | フォルダを開く |
| `Space` / `Enter` | レイヤーの表示切替 |
| `e` | PNG として書き出し (`<name>_001.png`, `<name>_002.png`, ...) |
| `q` / `Ctrl+C` | 終了 |

### レイヤー一覧表示

```bash
# ツリー形式（デフォルト）
psdcompose <file.psd> -layers
psdcompose <file.psd> -layers=tree

# フラットなパス形式
psdcompose <file.psd> -layers=list
```

### PNG 書き出し（非インタラクティブ）

```bash
psdcompose <file.psd> -w output.png [layer-path ...]
psdcompose <file.psd> -write output.png [layer-path ...]
```

`layer-path` を指定すると、そのレイヤーを表示状態にしてから合成します。パスは `/` 区切りで指定します。

```bash
# 例: "表情/笑い" レイヤーを選択して書き出し
psdcompose character.psd -w result.png 表情/笑い
```

## PSDTool レイヤー命名規則

| プレフィックス | 意味 |
|----------------|------|
| `*レイヤー名` | ラジオ選択（同グループ内の `*` 付きレイヤーと排他） |
| `!レイヤー名` | 常時表示（切替不可） |
| （なし） | 通常のトグル |

## 制限事項

- ブレンドモードは Normal のみサポート（他はすべて Normal として合成）
- TUIのプレビューは [Kitty グラフィクスプロトコル](https://sw.kovidgoyal.net/kitty/graphics-protocol/) 対応ターミナル（Kitty など）が必要
- Kitty グラフィクスプロトコル未対応のターミナル（例: WezTerm など）ではTUIプレビューは動作しません
