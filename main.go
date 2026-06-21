package main

import (
	"html/template"
	"log"
	"net/http"
)

// renderTemplate は、共通の layout.html と指定されたテンプレートファイルをマージしてレンダリングします。
// 開発中のテンプレート変更を即座に反映させるため、リクエストごとにパースを行います。
func renderTemplate(w http.ResponseWriter, tmpl string, data interface{}) {
	t, err := template.ParseFiles("templates/layout.html", "templates/"+tmpl)
	if err != nil {
		log.Printf("Error parsing template %s: %v", tmpl, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	err = t.ExecuteTemplate(w, "layout", data)
	if err != nil {
		log.Printf("Error executing template %s: %v", tmpl, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func main() {
	// 静的ファイル (CSSなど) の配信設定
	// /static/css/style.css などのパスでアクセス可能にします
	fs := http.FileServer(http.Dir("static"))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// ルート（ポータル画面）
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			renderTemplate(w, "error.html", nil)
			return
		}
		renderTemplate(w, "index.html", nil)
	})

	// ログイン画面
	http.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// ログイン成功モック: ダッシュボードへリダイレクト
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
		renderTemplate(w, "login.html", nil)
	})

	// ユーザー登録画面
	http.HandleFunc("/registration", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// 登録成功モック: ログイン画面へリダイレクト
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		renderTemplate(w, "registration.html", nil)
	})

	// 同意画面
	http.HandleFunc("/consent", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// 同意完了モック: ポータルへリダイレクト
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		renderTemplate(w, "consent.html", nil)
	})

	// ダッシュボード画面
	http.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		renderTemplate(w, "dashboard.html", nil)
	})

	// エラー画面
	http.HandleFunc("/error", func(w http.ResponseWriter, r *http.Request) {
		renderTemplate(w, "error.html", nil)
	})

	// ログアウト処理
	http.HandleFunc("/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			// ログアウト完了モック: ポータルへリダイレクト
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	log.Println("Server starting on http://localhost:3000")
	if err := http.ListenAndServe(":3000", nil); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
