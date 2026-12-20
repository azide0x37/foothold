// Package portal serves the offline setup page on the temporary access point.
package portal

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/azide0x37/foothold/internal/config"
)

//go:embed web/*
var files embed.FS
var page = template.Must(template.ParseFS(files, "web/index.html"))

type WiFi struct{ SSID, Password string }

func (c WiFi) Validate() error {
	if !utf8.ValidString(c.SSID) || len(c.SSID) < 1 || len(c.SSID) > 32 || strings.ContainsAny(c.SSID, "\x00\r\n") {
		return errors.New("Enter the network name exactly as it appears, up to 32 bytes.")
	}
	if len(c.Password) < 8 || len(c.Password) > 63 || !utf8.ValidString(c.Password) || strings.ContainsAny(c.Password, "\x00\r\n") {
		return errors.New("Use a WPA2 Wi-Fi password between 8 and 63 bytes.")
	}
	return nil
}

type Options struct {
	Host, ID, Services, WebApp string
	Demo, Retry                bool
	Networks                   []string
	Joined                     chan<- WiFi
}

func New(o Options) http.Handler {
	var b [24]byte
	rand.Read(b[:])
	token := hex.EncodeToString(b[:])
	var submitted atomic.Bool
	homeURL := config.Setup{ID: o.ID}.HomeURL()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'nonce-"+token+"'; img-src 'self' blob:; script-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		render := func(status int, msg string, joining bool) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(status)
			_ = page.Execute(w, struct {
				ID, Token, Message, HomeURL, Services, WebApp string
				Demo, Joining                                 bool
				Networks                                      []string
			}{
				o.ID, token, msg, homeURL, o.Services, o.WebApp, o.Demo, joining, o.Networks,
			})
		}
		if r.Host != o.Host && r.Host != o.Host+":80" {
			if r.Method == http.MethodGet && !o.Demo {
				http.Redirect(w, r, "http://"+config.SetupIP+"/", http.StatusFound)
			} else {
				http.Error(w, "Use the setup address on your card.", http.StatusForbidden)
			}
			return
		}
		if r.Method == http.MethodGet {
			switch r.URL.Path {
			case "/portal.css", "/portal.js", "/jsQR.min.js", "/mark.svg":
				data, _ := files.ReadFile("web" + r.URL.Path)
				switch r.URL.Path {
				case "/portal.css":
					w.Header().Set("Content-Type", "text/css")
				case "/mark.svg":
					w.Header().Set("Content-Type", "image/svg+xml")
				default:
					w.Header().Set("Content-Type", "text/javascript")
				}
				w.Write(data)
			case "/":
				msg := ""
				if o.Retry {
					msg = "Foothold couldn’t join. Check the name and password, and make sure 2.4 GHz Wi-Fi is on."
				}
				render(200, msg, submitted.Load())
			default:
				http.Redirect(w, r, "/", http.StatusFound)
			}
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/join" || r.URL.RawQuery != "" {
			http.Error(w, "Use the setup form.", http.StatusMethodNotAllowed)
			return
		}
		origin := r.Header.Get("Origin")
		mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if (origin != "" && origin != "http://"+o.Host) || mediaType != "application/x-www-form-urlencoded" {
			http.Error(w, "Use the setup form.", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2048)
		if err := r.ParseForm(); err != nil || r.PostForm.Get("token") != token {
			http.Error(w, "Reopen setup and try again.", 403)
			return
		}
		wifi := WiFi{r.PostForm.Get("ssid"), r.PostForm.Get("password")}
		// Select by index into this setup session. Never normalize a broadcast
		// name or silently choose between a selection and a typed name.
		pick := r.PostForm.Get("network")
		if len(r.PostForm["network"]) > 1 || len(r.PostForm["ssid"]) > 1 {
			render(400, "Choose just one network.", false)
			return
		}
		if pick != "" && pick != "manual" {
			i, err := strconv.Atoi(pick)
			if err != nil || i < 0 || i >= len(o.Networks) || wifi.SSID != "" {
				render(400, "Choose a nearby network or enter a name, then try again.", false)
				return
			}
			wifi.SSID = o.Networks[i]
		}
		if err := wifi.Validate(); err != nil {
			render(400, err.Error(), false)
			return
		}
		if o.Services != "" && r.PostForm.Get("accept_services") != "yes" {
			render(400, "Review the shared services before connecting.", false)
			return
		}
		if o.Demo {
			render(200, "", true)
			return
		}
		if !submitted.CompareAndSwap(false, true) {
			render(http.StatusConflict, "", true)
			return
		}
		render(200, "", true)
		// Give the browser the handoff instructions before the only radio changes mode.
		_ = http.NewResponseController(w).Flush()
		o.Joined <- wifi
	})
}
