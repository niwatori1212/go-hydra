# 開発ステップ 4 完了レポート: Ory Kratos と連携したログイン（Login）機能の実装

本ドキュメントは、開発ステップ 4 の実施内容と確認方法の記録です。
ステップ 3 で作成したユーザーで実際にログインできるようになり、認証成功時に Kratos がセッション Cookie（`ory_kratos_session`）を発行するところまでを確認しました。

## 1. 実施内容

### フロー処理の共通化と Login ハンドラの追加
登録フローとログインフローは「フロー開始 ➔ フロー取得 ➔ フォーム描画」という処理が完全に同一のため、共通ハンドラへ一般化しました。

- ファイル: [kratos.go](file:///workspaces/go-hydra/kratos.go)
- **主な内容**:
  - `handleSelfServiceFlow`: フロー種別（`registration` / `login`）とテンプレート名を受け取る共通ハンドラ。ステップ 3 の `handleRegistration` の中身をそのまま一般化したもの。
  - `handleRegistration` / `handleLogin`: 共通ハンドラを呼び出すだけの薄いハンドラ。

### ログイン画面の動的レンダリング化
固定 HTML だったログインフォームを、登録画面と同じく **Kratos から取得したフォーム構成（`identifier`・`password`・CSRF トークン）を動的に描画する**方式へ変更しました。

- ファイル: [templates/login.html](file:///workspaces/go-hydra/templates/login.html)
- 認証失敗時のエラーメッセージ（例: "The provided credentials are invalid..."）は、フローの `ui.messages` として返ってくるため、`.Messages` の描画だけで表示されます。

### ルーティングの更新
[main.go](file:///workspaces/go-hydra/main.go) の `/login` を、モック（POST でダッシュボードへ遷移）から `handleLogin` 呼び出しへ差し替えました。

---

## 2. 動作確認方法

### サーバーの起動
```bash
go run .
```

### ブラウザでの確認
ローカルブラウザから `http://localhost:3000/login` にアクセスします。

1. `/login` へアクセス ➔ Kratos がログインフローを開始し、メールアドレス（`identifier`）とパスワードの入力フォームが表示される。
2. ステップ 3 で登録したユーザーの認証情報を入力して送信 ➔ 認証成功。**`ory_kratos_session` Cookie が発行され**、ポータル (`/`) へ戻る。
3. 誤ったパスワードで送信 ➔ ログイン画面が再表示され、フォーム上部にエラーメッセージが表示される。

> [!TIP]
> ブラウザの開発者ツール（Application ➔ Cookies ➔ `http://localhost:3000`）で、ログイン前後の Cookie の変化を観察できます。ログイン成功後に `ory_kratos_session` が追加されているはずです。

---

## 3. 技術的解説・Q&A

### Q1: `ory_kratos_session` Cookie はどのようなものか？

#### A: Kratos が認証成功時に発行する、セッションを表す Cookie です。今回の環境では以下の属性が付いています。

| 属性 | 値 | 意味 |
|---|---|---|
| `HttpOnly` | あり | JavaScript から読み取れない（XSS によるセッション窃取の防止） |
| `Secure` | あり | HTTPS でのみ送信される（`localhost` は例外的に安全なコンテキストとして http でも送信される） |
| `Path` | `/` | サイト全体で送信される |
| 有効期限 | 発行から 24 時間 | `session.lifespan` のデフォルト値 |

Cookie の値は暗号化されたセッショントークンであり、アプリ側で中身を解釈することはできません（する必要もありません）。ログイン状態の判定は、次のステップでこの Cookie を Kratos の `/sessions/whoami` API へ転送して検証することで行います。

### Q2: なぜログイン用のハンドラを新しく書かず、登録ハンドラを共通化したのか？

#### A: Kratos のセルフサービスフローは種類によらず同じプロトコルで動くためです。
登録もログインも、

1. `GET /self-service/{flowType}/browser` でフロー開始（CSRF Cookie 発行 + flow ID 付与）
2. `GET /self-service/{flowType}/flows?id=...` でフォーム構成を取得
3. `ui.nodes` を描画し、`ui.action` へ送信

という完全に同じ流れです。違いは URL 中のフロー種別と描画テンプレートだけなので、`handleSelfServiceFlow(w, r, flowType, tmpl)` に一般化しました。今後のステップで扱う recovery / verification / settings フローも、原理的には同じ形で追加できます。

### Q3: ログイン成功後、なぜポータル (`/`) に戻るのか？

#### A: `kratos.yml` の `default_browser_return_url` がポータルを指しているためです。
ログインフロー完了時、Kratos はセッション Cookie を `Set-Cookie` したうえで `default_browser_return_url`（= `http://localhost:3000/`）へ 303 リダイレクトします。特定のページへ戻したい場合は、フロー開始時に `?return_to=...` パラメータを付けます（`allowed_return_urls` に含まれる URL のみ許可）。

### Q4: すでにログイン済みの状態で `/login` にアクセスするとどうなるか？

#### A: Kratos がフローを開始せず、`default_browser_return_url` へそのままリダイレクトします。
有効な `ory_kratos_session` Cookie を持つブラウザが `/self-service/login/browser` にアクセスすると、Kratos は「すでにログイン済み」と判断してフローを作らずに戻します。そのため、ログイン済みユーザーが `/login` を開いてもログインフォームは表示されません（パスワード再確認が必要な操作では `?refresh=true` を付けて強制的に再認証フローを開始できます）。

### Q5: 認証失敗のエラーメッセージはどこから来るのか？

#### A: Kratos がフロー自体にエラーメッセージを埋め込んで返すためです。
誤った認証情報でフォームを送信すると、Kratos は同じフロー ID のまま `ui_url`（= `/login?flow=...`）へリダイレクトで戻します。このとき `fetchFlow` で取り直したフローの `ui.messages` に "The provided credentials are invalid..." というエラーが含まれており、テンプレートの `{{ range .Messages }}` がそれを描画します。アプリ側でエラー処理のコードを書く必要はありません。
