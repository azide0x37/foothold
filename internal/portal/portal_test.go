package portal

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestNetworkPicker(t *testing.T) {
	const name = " Loft:&🌿</option><script> "
	const urlBase = "http://10.77.0.1"
	for _, tc := range []struct {
		choice, typed, want string
	}{
		{"0", "", "Home"},
		{"1", "", name},
		{"manual", "Not listed", "Not listed"},
		{"", "Typed without JS", "Typed without JS"},
		{"1", "Conflicting", ""},
		{"-1", "", ""},
		{"2", "", ""},
		{"weird", "", ""},
		{"manual", "", ""},
		{"", "", ""},
	} {
		joined := make(chan WiFi, 1)
		h := New(Options{Host: "10.77.0.1", ID: "calm-fox", WebApp: "Paperless-ngx", Networks: []string{"Home", name}, Joined: joined})
		get := httptest.NewRecorder()
		h.ServeHTTP(get, httptest.NewRequest("GET", urlBase+"/", nil))
		body := get.Body.String()
		if !strings.Contains(body, `<select id="network"`) || !strings.Contains(body, html.EscapeString(name)) || strings.Contains(body, name) {
			t.Fatal("missing picker or unescaped network")
		}
		token := regexp.MustCompile(`name="token" value="([a-f0-9]+)"`).FindStringSubmatch(body)[1]
		form := url.Values{"token": {token}, "network": {tc.choice}, "ssid": {tc.typed}, "password": {"fixture-password"}}
		req := httptest.NewRequest("POST", urlBase+"/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if tc.want == "" {
			if res.Code != 400 || len(joined) != 0 || strings.Contains(res.Body.String(), "fixture-password") {
				t.Fatalf("invalid selection accepted or leaked for %+v", tc)
			}
			continue
		}
		if res.Code != 200 || len(joined) != 1 || (<-joined).SSID != tc.want || strings.Contains(res.Body.String(), html.EscapeString(name)) {
			t.Fatalf("wrong network or leaked scan on handoff for %+v", tc)
		}
	}
}

func TestSetupFlow(t *testing.T) {
	joined := make(chan WiFi, 2)
	h := New(Options{Host: "10.77.0.1", ID: "AA11BB", Joined: joined})
	get := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		return w
	}
	if r := get("http://captive.apple.com/hotspot-detect.html"); r.Code != 302 || r.Header().Get("Location") != "http://10.77.0.1/" {
		t.Fatal("captive redirect failed")
	}
	first := get("http://10.77.0.1/")
	if strings.Contains(first.Body.String(), `<select id="network"`) || !strings.Contains(first.Body.String(), `id="ssid" name="ssid" required`) {
		t.Fatal("manual entry missing with no scan results")
	}
	token := regexp.MustCompile(`name="token" value="([a-f0-9]+)"`).FindStringSubmatch(first.Body.String())
	if len(token) != 2 || first.Header().Get("Cache-Control") != "no-store" || first.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("missing form safeguards")
	}
	post := func(host, origin, csrf, ssid, pass string) int {
		values := url.Values{"token": {csrf}, "ssid": {ssid}, "password": {pass}}
		r := httptest.NewRequest(http.MethodPost, "http://"+host+"/join", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), pass) || strings.Contains(w.Body.String(), ssid) {
			t.Fatal("echoed credentials")
		}
		return w.Code
	}
	const host, origin, ssid, pass = "10.77.0.1", "http://10.77.0.1", "Test&House", "sample-fixture"
	if post("other.example", origin, token[1], ssid, pass) != 403 ||
		post(host, "http://other.example", token[1], ssid, pass) != 403 ||
		post(host, origin, "bad", ssid, pass) != 403 ||
		post(host, origin, token[1], "Bad\n[ipv4]", pass) != 400 ||
		post(host, origin, token[1], strings.Repeat("A", 2100), pass) != 403 || len(joined) != 0 {
		t.Fatal("accepted untrusted submission")
	}
	if post(host, origin, token[1], ssid, pass) != 200 || post(host, origin, token[1], ssid, pass) != 409 || len(joined) != 1 {
		t.Fatal("failed single-use handoff")
	}
	if got := <-joined; got != (WiFi{ssid, pass}) {
		t.Fatal("credentials changed")
	}
}

func TestAdditionalServicesRequireAgreement(t *testing.T) {
	joined := make(chan WiFi, 1)
	h := New(Options{Host: "10.77.0.1", ID: "AA11BB", Services: "TCP 1883, 2283", Joined: joined})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://10.77.0.1/", nil))
	token := regexp.MustCompile(`name="token" value="([a-f0-9]+)"`).FindStringSubmatch(w.Body.String())
	if len(token) != 2 || !strings.Contains(w.Body.String(), "TCP 1883, 2283") {
		t.Fatal("missing notice")
	}
	for _, v := range []string{"", "no", "yes"} {
		form := url.Values{"ssid": {"sample"}, "password": {"12345678"}, "token": {token[1]}, "accept_services": {v}}
		req := httptest.NewRequest("POST", "http://10.77.0.1/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		if v != "yes" && (res.Code != 400 || len(joined) != 0) || v == "yes" && (res.Code != 200 || len(joined) != 1) {
			t.Fatal("wrong consent behavior", v, res.Code)
		}
	}
}

func TestWebOnlyConsentAndHandoff(t *testing.T) {
	joined := make(chan WiFi, 1)
	h := New(Options{Host: "10.77.0.1", ID: "calm-fox", WebApp: "Paperless-ngx", Services: "Accessible on port 8000.", Joined: joined})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://10.77.0.1/", nil))
	check := func(body string) {
		if strings.Contains(body, "Jellyfin") || strings.Contains(body, "your TV") || !strings.Contains(body, "Paperless-ngx") {
			t.Fatal("wrong instructions for a web-only kit")
		}
	}
	check(w.Body.String())
	match := regexp.MustCompile(`name="token" value="([a-f0-9]+)"`).FindStringSubmatch(w.Body.String())
	if len(match) != 2 {
		t.Fatal("missing form token")
	}
	values := url.Values{"token": {match[1]}, "ssid": {"House"}, "password": {"fixture-password"}}
	submit := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://10.77.0.1/join", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://10.77.0.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if resp := submit(); resp.Code == 200 || len(joined) != 0 {
		t.Fatal("missing approval allowed")
	}
	values.Set("accept_services", "yes")
	resp := submit()
	if resp.Code != 200 || len(joined) != 1 || !strings.Contains(resp.Body.String(), "http://foothold-calm-fox.local/") {
		t.Fatal("missing approved handoff")
	}
	check(resp.Body.String())
}
