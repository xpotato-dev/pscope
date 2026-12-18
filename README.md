# pscope

呼び出し元が渡した許可を、処理の開始直前に同じGoプロセス内で照合する開発版ライブラリです。Hubや外部サービスは不要です。

## CLIの状態確認

Go 1.26以降を用意し、チェックアウトしたリポジトリのルートで実行します。

```sh
go run ./cmd/pscope status
```

`state` は `not-configured`、`issuance_available` と `effect_available` は `false` です。`status` は許可の範囲や期限を表示せず、個別操作の実行可否も判定しません。許可の発行・変更・延長や処理の起動はできません。

## 組み込み範囲

`pscope.NewGate()` は、意図・試行・主体・操作・対象範囲・世代・期限を照合し、許可を一回だけ消費します。呼び出し元の認証、許可の発行、再起動をまたぐ記録、OSレベルの実行制御は含みません。

## 旧名からの移行

Go の import 先は `github.com/xpotato-dev/pscope`、CLI 名は `pscope` です。旧名 `permit` の起動コマンドと import 先は更新してください。旧CLI名の別名は同梱していません。JSON の識別子 `permit.status.v1` と各フィールドの意味は変わりません。

## 検証

外部Goモジュールへの依存はありません。`go test -mod=readonly ./...` で検証できます。

## ライセンス

[Apache License 2.0](LICENSE) · [著作権表示](NOTICE)
