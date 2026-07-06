# 開発ステップ 3 完了レポート: Ory Kratos と連携したユーザー登録（Registration）機能の実装

本ドキュメントは、開発ステップ 3 の実施内容と確認方法の記録です。
ステップ 2 までは静的なモックでしたが、本ステップで初めて **実際に Ory Kratos と通信** し、ユーザー登録を完了できるようになりました。

## 1. 実施内容

### Kratos 連携ロジックの追加
Kratos のセルフサービスフローを扱う処理を新規ファイルにまとめました。

- ファイル: [kratos.go](file:///workspaces/go-hydra/kratos.go)
- **主な内容**:
  - `handleRegistration`: `/registration` のハンドラ。フローの開始・取得・描画を行う。
  - `fetchFlow`: Kratos からフロー情報（フォーム構成）をサーバー側で取得する。
  - `buildFormView` / `formView`: Kratos が返す UI ノードを、テンプレートで扱いやすい形へ変換する。

### 登録画面の動的レンダリング化
これまで固定の HTML だった登録フォームを、**Kratos から取得したフォーム構成（フィールド・CSRF トークン）を動的に描画する**方式へ変更しました。

- ファイル: [templates/registration.html](file:///workspaces/go-hydra/templates/registration.html)
- Kratos の各 UI ノード（`input`）を種類ごとに描画：
  - `hidden`（CSRF トークン・引き継ぎ用の email）→ 隠しフィールド
  - `email` / `password` 等 → ラベル付き入力欄（バリデーションエラーも各欄の下に表示）
  - `submit` → ボタン（主操作 `method` は `btn-primary`、「戻る」等は `btn-secondary`）

### ルーティングの更新
[main.go](file:///workspaces/go-hydra/main.go) の `/registration` を、モックのリダイレクトから `handleRegistration` 呼び出しへ差し替えました。

### スタイルの追加
フローのメッセージ表示用スタイル（`.message`, `.field-message`）と、ボタンが連続する場合の余白を追加しました。
- ファイル: [static/css/style.css](file:///workspaces/go-hydra/static/css/style.css)

---

## 2. 動作確認方法

### サーバーの起動
```bash
go run .
```
> [!NOTE]
> ファイルが `main.go` と `kratos.go` の 2 つに分かれたため、`go run main.go` ではなく **`go run .`**（パッケージ全体）で起動してください。

### ブラウザでの確認
ローカルブラウザから `http://localhost:3000/` にアクセスし、登録画面へ進みます。

1. 「新規登録」へアクセス ➔ Kratos がフローを開始し、登録フォームが表示される。
2. **メールアドレス**を入力して送信 ➔ パスワード入力画面へ進む（Kratos v1.x は2段階登録のため）。
3. **パスワード**を入力して送信 ➔ 登録完了。セッション Cookie (`ory_kratos_session`) が発行され、ポータル (`/`) へ戻る。
4. パスワードが弱い／漏洩済みの場合などは、各入力欄の下に Kratos からのエラーメッセージが表示される。

---

## 3. 技術的解説・Q&A

### Q1: なぜ「ブラウザ向け URL」と「内部 URL」の 2 つを使い分けているのか？

#### A: ブラウザからの通信とサーバー（コンテナ）からの通信で、Kratos への到達経路が異なるためです。
本プロジェクトの Devcontainer では、Go アプリは DB コンテナのネットワーク上で動作しており、Kratos は別コンテナです。

- **ブラウザ → Kratos**: ホストに公開されたポート経由。`http://localhost:4433`（`kratosBrowserURL`）を使います。フロー開始のリダイレクトや、フォームの送信先（`action`）がこれにあたります。
- **Go サーバー → Kratos**: Docker ネットワーク内のサービス名経由。`http://kratos:4433`（`kratosInternalURL`）を使います。フロー情報をサーバー側で取得する `fetchFlow` がこれにあたります。

フォームの `action` URL は Kratos が `serve.public.base_url`（=`localhost:4433`）を基に生成して返すため、ブラウザからの送信は自動的に正しい公開 URL へ向かいます。

### Q2: 登録フォームを固定 HTML で書かず、Kratos から動的に組み立てるのはなぜ？

#### A: フォームの構成（必要な項目・CSRF トークン・送信先）を決めるのは Kratos 側であり、その「真実」をそのまま描画するのが正しい連携方法だからです。
特に **CSRF トークン**はフローごとに発行される値で、ハードコードできません。`fetchFlow` で取得した `ui.nodes` をそのまま `<input>` に展開することで、Kratos のスキーマ変更（項目追加など）にもアプリ側の修正なしで追従できます。本ステップで登録が2段階（メール ➔ パスワード）に分かれていても、各画面で返ってきたノードを描画するだけで対応できているのはこのためです。

### Q3: CSRF 保護はどのように成立しているのか？

#### A: 「Cookie に保存された値」と「フォーム内の hidden な csrf_token」の一致を Kratos が検証することで成立します。
1. フロー開始時、Kratos は CSRF Cookie（`csrf_token_...`）をブラウザに発行します。
2. フォーム取得時、`handleRegistration` はブラウザの Cookie を Kratos へ転送します（転送しないと検証に失敗します）。
3. 取得したフォームには Kratos が hidden フィールドとして `csrf_token` を埋め込んでいます。
4. 送信時、ブラウザは Cookie と hidden の `csrf_token` を両方 Kratos へ送り、Kratos が両者の一致を確認します。

> [!NOTE]
> Kratos の CSRF/セッション Cookie には `Secure` 属性が付きます。ブラウザは `http://localhost` を安全なコンテキストとして扱うため http でも動作しますが、`curl` 等のツールでは `Secure` Cookie を保存しない点に注意してください。

### Q4: 登録完了後に自動でログイン状態になるのはなぜ？

#### A: `kratos.yml` の登録フロー設定に `session` フックが指定されているためです。
```yaml
selfservice.flows.registration.after.password.hooks:
  - hook: session
```
これにより、登録成功と同時に Kratos がセッションを発行し、`ory_kratos_session` Cookie をブラウザにセットしたうえで `default_browser_return_url`（=ポータル `/`）へリダイレクトします。このセッション Cookie の検証は、次のステップ（ログイン／ダッシュボード）で扱います。
