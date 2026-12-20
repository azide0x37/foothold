package relay

import (
	"html/template"
	"net/http"
)

var statusPage = template.Must(template.New("status").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>TV connection · Foothold</title>
<style>
:root{font:100%/1.5 system-ui,sans-serif;color:#133a35;background:#f7f8f2}
main{margin:8vh auto;padding:0 1.3rem;max-width:28rem}h1{font-size:2.2rem;letter-spacing:-.05em;line-height:1.1}
header{display:flex;align-items:center;gap:.65rem;font-size:1.25rem;font-weight:700}
header span{background:#133a35;color:#bbf965;padding:.25rem .7rem;border-radius:.55rem}
code{display:block;font:600 clamp(.95rem,4.5vw,1.3rem)/1.5 ui-monospace,monospace;background:#bbf965;color:#133a35;padding:1rem;border-radius:.7rem;overflow-wrap:anywhere}
a{color:inherit}p{margin:1rem 0}
section{margin-top:2rem;border-top:1px solid #8ba29b}
h2{font-size:1.25rem;letter-spacing:-.025em;margin-bottom:0}
section code{background:transparent;color:inherit;border:1px solid #8ba29b;font-size:1rem;padding:.65rem .85rem;margin:.5rem 0}
@media(prefers-color-scheme:dark){:root{color:#f1f8ed;background:#102422}}
</style>
<main>
<header><span aria-hidden="true">▶</span> Foothold</header>
{{if .Ready}}<h1>Jellyfin is ready.</h1>
<p>Open Jellyfin on your TV. If you don’t see the server, add this address and sign in.</p>
<a href="{{.Address}}"><code>{{.Address}}</code></a>
<p>You can also tap the address to open Jellyfin here.</p>
{{else}}<h1>Wi-Fi connected.</h1>
<p>The Pi is still waiting for Jellyfin through WireGuard. Refresh in a moment. If it stays here, ask the server owner to check the connection.</p>
<a href="/tv">Check again</a>{{end}}
{{with .Services}}
<section>
<h2>{{if .Dynamic}}Shared services{{else}}Prepared ports{{end}}</h2>
{{if .Paused}}<p>The Pi couldn’t confirm the current sharing settings. Extra services are paused until it reconnects.</p>
{{else if .Ports}}
<p>Use these addresses in your apps. {{if .Dynamic}}Refresh to see changes.{{else}}Ask the library owner which ports are enabled.{{end}}</p>
{{range .Ports}}<code>{{$.IP}}:{{.}}</code>{{end}}
{{else if not .Conflict}}<p>No extra services are shared right now.</p>{{end}}
{{if .Conflict}}<p>One or more ports couldn’t open on this Pi.</p>{{end}}
</section>
{{end}}
<p><a href="http://{{.IP}}/">All shared services</a></p>
</main></html>`))

func status(w http.ResponseWriter, ip string, ready bool, services *serviceStatus) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_ = statusPage.Execute(w, struct {
		Address, IP string
		Ready       bool
		Services    *serviceStatus
	}{"http://" + ip + ":8096", ip, ready, services})
}
