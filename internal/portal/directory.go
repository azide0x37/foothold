package portal

import (
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/azide0x37/foothold/internal/config"
)

// DirectoryState contains only data safe to display on the viewing LAN.
type DirectoryState struct {
	WebName                           string
	WebPort                           uint16
	Ready, Paused, Checking, Conflict bool
	Ports                             []uint16
	Listings                          config.Listings
}

type entry struct {
	Name, Detail, Icon string
	Address, Link      string
	Port               uint16
	Waiting            bool
}

type directoryView struct {
	LocalName, TV                       string
	Preview, Paused, Checking, Conflict bool
	Services                            []entry
}

var directoryPage = template.Must(template.ParseFS(files, "web/directory.html"))

func service(port uint16, host string, labels config.Listings) entry {
	address := net.JoinHostPort(host, strconv.Itoa(int(port)))
	item := entry{Port: port, Address: address, Icon: "tcp"}
	scheme := "http"
	label, custom := labels[port]
	switch {
	case port == config.MediaPort:
		item.Name, item.Detail, item.Icon = "Jellyfin", "Movies and TV", "film"
	case custom:
		item.Name, scheme = label.Name, label.Scheme
		if scheme == "http" || scheme == "https" {
			item.Detail, item.Icon = "Web app", "web"
		}
	case port == 2283:
		item.Name, item.Detail, item.Icon = "Immich", "Photos and videos", "photo"
	case port == 8123:
		item.Name, item.Detail, item.Icon = "Home Assistant", "Home controls", "house"
	case port == 1883 || port == 8883:
		item.Name, item.Icon, scheme = "MQTT", "radio", "tcp"
		if port == 8883 {
			item.Name = "MQTT over TLS"
		}
	default:
		item.Name, scheme = fmt.Sprintf("TCP %d", port), "tcp"
	}
	if scheme == "http" || scheme == "https" {
		item.Link = (&url.URL{Scheme: scheme, Host: address, Path: "/"}).String()
	}
	return item
}

func directoryData(localName, ip, target string, preview bool, state DirectoryState) directoryView {
	if state.WebName != "" {
		app := service(state.WebPort, target, config.Listings{state.WebPort: {Scheme: "http", Name: state.WebName}})
		if !state.Ready {
			app.Detail, app.Link, app.Waiting = "Waiting for the app", "", true
		}
		return directoryView{LocalName: localName, Preview: preview, Services: []entry{app}}
	}
	media := service(config.MediaPort, target, nil)
	if !state.Ready {
		media.Detail, media.Link, media.Waiting = "Waiting for the library", "", true
	}
	view := directoryView{
		LocalName: localName, TV: "http://" + net.JoinHostPort(ip, strconv.Itoa(config.MediaPort)),
		Preview: preview, Paused: state.Paused, Checking: state.Checking, Conflict: state.Conflict,
		Services: []entry{media},
	}
	if state.Paused || state.Checking {
		return view
	}
	for _, port := range state.Ports {
		if port < 1024 || port == config.MediaPort {
			continue
		}
		view.Services = append(view.Services, service(port, target, state.Listings))
	}
	// Put web apps first, keeping the port order stable within each group.
	slices.SortStableFunc(view.Services[1:], func(a, b entry) int {
		if (a.Link == "") == (b.Link == "") {
			return 0
		}
		if a.Link != "" {
			return -1
		}
		return 1
	})
	return view
}

// Directory is served only after association. Unlike the captive setup
// handler it has no credentials, form actions, or catch-all redirects.
func Directory(localName, ip string, preview bool, snapshot func() DirectoryState) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-DNS-Prefetch-Control", "off")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Read only", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.IsAbs() || r.URL.RawQuery != "" {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/", "/services":
			target := localName
			if strings.TrimSuffix(r.Host, ":80") == ip {
				target = ip
			}
			view := directoryData(localName, ip, target, preview, snapshot())
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			name := "directory.html"
			if r.URL.Path == "/services" {
				name = "services"
			}
			_ = directoryPage.ExecuteTemplate(w, name, view)
		case "/directory.css", "/directory.js", "/mark.svg", "/case.webp":
			kind := map[string]string{
				"/directory.css": "text/css; charset=utf-8",
				"/directory.js":  "text/javascript; charset=utf-8",
				"/mark.svg":      "image/svg+xml; charset=utf-8",
				"/case.webp":     "image/webp",
			}[r.URL.Path]
			w.Header().Set("Content-Type", kind)
			body, _ := files.ReadFile("web" + r.URL.Path)
			w.Write(body)
		default:
			http.NotFound(w, r)
		}
	})
}
