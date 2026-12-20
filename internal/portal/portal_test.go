package portal

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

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
