package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
)

// handleRegistration は Kratos の Registration（ユーザー登録）フローを処理します。
func handleRegistration(w http.ResponseWriter, r *http.Request) {
	handleSelfServiceFlow(w, r, "registration", "registration.html")
}

// handleLogin は Kratos の Login（ログイン）フローを処理します。
// 認証に成功すると Kratos がセッション Cookie（ory_kratos_session）を発行し、
// default_browser_return_url へリダイレクトします。
func handleLogin(w http.ResponseWriter, r *http.Request) {
	handleSelfServiceFlow(w, r, "login", "login.html")
}

// handleSelfServiceFlow は Kratos のセルフサービスフロー（登録・ログイン）を処理する共通ハンドラです。
//
// 処理の流れ:
//  1. flow ID がない場合: Kratos のブラウザ向けフロー開始エンドポイントへリダイレクトする。
//     Kratos は CSRF Cookie を発行したうえで、flow ID 付きで本ハンドラ（ui_url）へ戻してくる。
//  2. flow ID がある場合: その flow をサーバー側で取得し、Kratos が返したフォーム構成
//     （入力フィールド・CSRF トークン）を動的に HTML へレンダリングする。
//
// フォームの送信先（action）は Kratos の公開エンドポイントになっているため、
// ユーザーが送信するとブラウザから直接 Kratos へデータが渡り、フローが完了する。
func handleSelfServiceFlow(w http.ResponseWriter, r *http.Request, flowType, tmpl string) {
	startURL := kratosBrowserURL + "/self-service/" + flowType + "/browser"
	flowID := r.URL.Query().Get("flow")

	// flow ID が無ければ、Kratos にフローを開始させる（CSRF Cookie の発行 + flow ID の付与）。
	if flowID == "" {
		http.Redirect(w, r, startURL, http.StatusSeeOther)
		return
	}

	// ブラウザの Cookie を転送して flow を取得する（CSRF 検証のため Cookie が必須）。
	flow, cookies, err := fetchFlow(flowType, flowID, r.Header.Get("Cookie"))
	if err != nil {
		// flow が期限切れ・無効などで取得できない場合は、新しいフローを開始し直す。
		log.Printf("failed to fetch %s flow: %v", flowType, err)
		http.Redirect(w, r, startURL, http.StatusSeeOther)
		return
	}

	// Kratos が更新した Cookie（continuity など）があればブラウザへ伝播させる。
	for _, c := range cookies {
		http.SetCookie(w, c)
	}

	renderTemplate(w, tmpl, buildFormView(flow))
}

// Kratos には 2 種類のベース URL が必要です。
//   - kratosBrowserURL: ブラウザ（ユーザーのPC）から直接アクセスさせる公開 URL。
//     フローの開始リダイレクトやフォームの送信先に使用します。
//   - kratosInternalURL: Go サーバー（コンテナ内）から Kratos へ直接通信するための内部 URL。
//     Devcontainer の構成上、サーバーは localhost ではなく Docker のサービス名で Kratos に到達します。
//
// フロー情報の取得はサーバー側で行うため kratosInternalURL を使い、
// ブラウザを誘導するリダイレクト先には kratosBrowserURL を使います。
const (
	kratosBrowserURL  = "http://localhost:4433"
	kratosInternalURL = "http://kratos:4433"
)

// kratosFlow は Kratos のセルフサービスフロー（登録・ログインなど）のレスポンスのうち、
// フォーム描画に必要な部分だけを表します。
type kratosFlow struct {
	ID string   `json:"id"`
	UI kratosUI `json:"ui"`
}

// kratosUI はフォームを構成するための情報（送信先・メソッド・各入力フィールド）を持ちます。
type kratosUI struct {
	Action   string          `json:"action"`
	Method   string          `json:"method"`
	Nodes    []kratosNode    `json:"nodes"`
	Messages []kratosMessage `json:"messages"`
}

// kratosNode はフォーム上の 1 要素（入力欄・ボタン・CSRFトークンなど）を表します。
type kratosNode struct {
	Type       string               `json:"type"`  // "input" / "img" / "a" / "text" など
	Group      string               `json:"group"` // "default" / "password" など
	Attributes kratosNodeAttributes `json:"attributes"`
	Messages   []kratosMessage      `json:"messages"`
	Meta       kratosMeta           `json:"meta"`
}

type kratosNodeAttributes struct {
	Name         string `json:"name"`
	Type         string `json:"type"` // input の type 属性: "hidden" / "email" / "password" / "submit" など
	Value        any    `json:"value"`
	Required     bool   `json:"required"`
	Disabled     bool   `json:"disabled"`
	Autocomplete string `json:"autocomplete"`
}

type kratosMeta struct {
	Label *kratosMessage `json:"label"`
}

// kratosMessage はラベルやバリデーションエラーなど、ユーザーへ表示するメッセージです。
type kratosMessage struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
	Type string `json:"type"` // "info" / "error" / "success"
}

// fetchFlow は Kratos からセルフサービスフローの情報を取得します。
// flowType は "registration" や "login" を指定します。
// ブラウザが持つ Cookie（CSRF・continuity）を Kratos へ転送する必要があるため、cookie を引き渡します。
// あわせて Kratos が返す Set-Cookie をブラウザへ伝播させるために、レスポンスの Cookie も返します。
func fetchFlow(flowType, flowID, cookie string) (*kratosFlow, []*http.Cookie, error) {
	endpoint := fmt.Sprintf("%s/self-service/%s/flows?id=%s",
		kratosInternalURL, flowType, url.QueryEscape(flowID))

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, nil, fmt.Errorf("kratos returned status %d: %s", resp.StatusCode, body)
	}

	var flow kratosFlow
	if err := json.NewDecoder(resp.Body).Decode(&flow); err != nil {
		return nil, nil, fmt.Errorf("failed to decode flow: %w", err)
	}
	return &flow, resp.Cookies(), nil
}

// ---- テンプレート描画用のモデル ----

// formView は Kratos のフロー情報を、HTML テンプレートで扱いやすい形に整えたものです。
type formView struct {
	Action   string
	Method   string
	Fields   []formField
	Messages []formMessage
}

// formField は描画する入力要素 1 つ分の情報です。
type formField struct {
	Name         string
	Type         string
	Value        string
	Label        string
	Required     bool
	Disabled     bool
	Autocomplete string
	Primary      bool // 送信ボタンの主操作（method）かどうか。装飾の出し分けに使う。
	Messages     []formMessage
}

type formMessage struct {
	Text string
	Type string
}

// buildFormView は Kratos のフロー（kratosFlow）を、テンプレートで使う formView へ変換します。
// 入力欄の動的レンダリングに必要な情報（CSRF トークンを含む）はすべて Kratos の nodes から得られます。
func buildFormView(flow *kratosFlow) formView {
	view := formView{
		Action: flow.UI.Action,
		Method: flow.UI.Method,
	}

	for _, m := range flow.UI.Messages {
		view.Messages = append(view.Messages, formMessage{Text: m.Text, Type: m.Type})
	}

	for _, n := range flow.UI.Nodes {
		// このアプリでは input 要素（テキスト・パスワード・隠しフィールド・送信ボタン）のみ扱います。
		if n.Type != "input" {
			continue
		}

		field := formField{
			Name:         n.Attributes.Name,
			Type:         n.Attributes.Type,
			Value:        valueToString(n.Attributes.Value),
			Required:     n.Attributes.Required,
			Disabled:     n.Attributes.Disabled,
			Autocomplete: n.Attributes.Autocomplete,
			// 送信ボタンのうち、認証メソッド本体の実行（name="method"）を主操作として扱う。
			// 「前の画面に戻る」(name="screen") などは副操作として別装飾にする。
			Primary: n.Attributes.Type == "submit" && n.Attributes.Name == "method",
		}
		if n.Meta.Label != nil {
			field.Label = n.Meta.Label.Text
		}
		for _, m := range n.Messages {
			field.Messages = append(field.Messages, formMessage{Text: m.Text, Type: m.Type})
		}
		view.Fields = append(view.Fields, field)
	}

	return view
}

// valueToString は JSON の値（文字列・真偽値・数値など）を HTML の value 属性向けの文字列へ変換します。
func valueToString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}
