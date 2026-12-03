package browser

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

func redirectMiniAppPath(w http.ResponseWriter, r *http.Request, path string) {
	query := r.URL.Query()
	query.Del("tab")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	target := path
	if queryString := query.Encode(); queryString != "" {
		target += "?" + queryString
	}
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

var repositoryPath = regexp.MustCompile(`^/[uo]/[a-f0-9-]{36}/[a-z0-9-]{1,63}(/(issues|discussions)/[1-9][0-9]{0,15})?$`)

func serveMiniApp(w http.ResponseWriter, r *http.Request) {
	page := ""
	switch r.URL.Path {
	case "/miniapp":
		page = "miniapp.html"
		query := r.URL.Query()
		nested, _ := url.Parse(query.Get("liff.state"))
		if nested != nil && !nested.IsAbs() && nested.Host == "" && repositoryPath.MatchString(nested.Path) {
			page = "miniapp/repositories.html"
			break
		}
		menu := query.Get("menu")
		if menu == "" && nested != nil {
			menu = nested.Query().Get("menu")
		}
		switch menu {
		case "home", "enterprises", "organizations", "teams", "account", "group-setup":
			target := url.Values{"section": []string{menu}}
			if menu == "group-setup" {
				group := query.Get("group")
				if group == "" && nested != nil {
					group = nested.Query().Get("group")
				}
				target.Set("setupGroup", group)
			}
			r.URL.RawQuery = target.Encode()
			redirectMiniAppPath(w, r, "/miniapp")
			return
		case "attendance", "missing-punch", "correction", "leave", "review", "repositories":
			query.Del("menu")
			if menu == "attendance" {
				group := query.Get("group")
				if group == "" && nested != nil {
					group = nested.Query().Get("group")
				}
				query.Del("group")
				if group != "" {
					query.Set("attendanceGroup", group)
				}
			}
			r.URL.RawQuery = query.Encode()
			redirectMiniAppPath(w, r, "/miniapp/"+menu)
			return
		}
		leave := query.Has("leave") || (nested != nil && nested.Query().Has("leave"))
		journal := query.Has("journal") || (nested != nil && nested.Query().Has("journal"))
		if journal {
			page = "miniapp/feed.html"
		} else if leave {
			redirectMiniAppPath(w, r, "/miniapp/leave")
			return
		} else if query.Has("launch") || query.Has("liff.state") {
			page = "miniapp/punch.html"
		}
	case "/miniapp/history":
		redirectMiniAppPath(w, r, "/miniapp/attendance")
		return
	case "/project-overview":
		page = "project-overview.html"
	case "/repository-overview":
		page = "repository-overview.html"
	case "/miniapp/attendance":
		if tab := r.URL.Query().Get("tab"); tab != "" {
			path := map[string]string{
				"history":    "/miniapp/attendance",
				"leave":      "/miniapp/leave",
				"correction": "/miniapp/correction",
				"review":     "/miniapp/review",
			}[tab]
			if path != "" {
				redirectMiniAppPath(w, r, path)
				return
			}
		}
		page = "miniapp/attendance.html"
	case "/miniapp/leave", "/miniapp/missing-punch", "/miniapp/correction", "/miniapp/review", "/miniapp/document-recognition", "/miniapp/object-templates", "/miniapp/pdf-text-extraction", "/miniapp/weather", "/miniapp/punch", "/miniapp/repositories", "/miniapp/projects", "/miniapp/explore", "/miniapp/dashboard", "/miniapp/feed":
		page = strings.TrimPrefix(r.URL.Path, "/") + ".html"
	default:
		if !repositoryPath.MatchString(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		page = "miniapp/repositories.html"
		if len(strings.Split(r.URL.Path, "/")) == 6 && len(r.CookiesNamed("__Host-session")) == 0 {
			page = "repository-overview.html"
		}
	}
	contents, err := ReadFile(page)
	if err != nil {
		http.Error(w, "無法載入頁面。", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Permissions-Policy", "geolocation=(self)")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src "+ScriptPolicy(contents)+"; style-src 'self'; connect-src 'self' https://api.line.me https://access.line.me https://liff.line.me https://liff.line-scdn.net; frame-src https://access.line.me; img-src 'self' data: https://profile.line-scdn.net; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = w.Write(contents)
}

func Register(mux *http.ServeMux) error {
	if err := Validate(); err != nil {
		return err
	}
	mux.HandleFunc("GET /project-overview", serveMiniApp)
	mux.HandleFunc("GET /repository-overview", serveMiniApp)
	for _, route := range []string{"/miniapp/document-recognition", "/miniapp/object-templates", "/miniapp/pdf-text-extraction", "/miniapp/weather", "/miniapp", "/miniapp/attendance", "/miniapp/history", "/miniapp/missing-punch", "/miniapp/correction", "/miniapp/review", "/miniapp/punch", "/miniapp/leave", "/miniapp/repositories", "/miniapp/projects", "/miniapp/explore", "/miniapp/dashboard", "/miniapp/feed"} {
		mux.HandleFunc("GET "+route, serveMiniApp)
	}
	for _, owner := range []string{"u", "o"} {
		mux.HandleFunc("GET /"+owner+"/{ownerKey}/{slug}", serveMiniApp)
		for _, kind := range []string{"issues", "discussions"} {
			mux.HandleFunc("GET /"+owner+"/{ownerKey}/{slug}/"+kind+"/{number}", serveMiniApp)
		}
	}
	mux.HandleFunc("GET /geolocation-test", func(w http.ResponseWriter, r *http.Request) {
		contents, err := ReadFile("geolocation-test.html")
		if err != nil {
			http.Error(w, "frontend unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src "+ScriptPolicy(contents)+"; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Permissions-Policy", "geolocation=(self)")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = w.Write(contents)
	})
	mux.Handle("GET /assets/", Assets())
	mux.Handle("GET /_next/", Assets())
	return nil
}
