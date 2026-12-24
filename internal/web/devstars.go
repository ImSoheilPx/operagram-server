package web

import (
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// devStarsPage serves GET /payments/dev-stars, the hand-off page of the
// built-in dev Stars checkout. While the crypto checkout has no payment
// provider switched on (OperaGram's self-hosted default: rpc's
// cryptoTopupActive is nil) the Top Up and Gift Stars payment forms point
// their URL here. Like the crypto checkout's own hand-off page it posts the
// payment credentials {"type":"telesrv_dev","form_id":"<id>"} to the app:
// TelegramWebviewProxy in Android/Desktop, postMessage when framed by Web K.
//
// The page is mounted outside publicSecurityHeaders (prefix /payments/) so
// the web client can frame it; it sets its own CSP frame-ancestors instead.
var devStarsTemplate = template.Must(template.New("dev-stars").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer"><title>{{.AppName}} Stars</title><style>
body{font:16px/1.5 system-ui,sans-serif;background:#f4f6f8;color:#17212b;margin:0;padding:24px}
.card{max-width:420px;margin:12vh auto;background:#fff;border-radius:16px;padding:28px;box-shadow:0 8px 32px #0002;text-align:center}
h1{margin:0 0 8px;font-size:20px}p{margin:8px 0;color:#53606d}
</style></head><body data-form-id="{{.FormID}}" data-title="{{.Title}}"><main class="card"><h1>{{.AppName}}</h1>
<p id="progress">Completing the purchase…</p>
<p id="fallback" hidden>Open this page from the {{.AppName}} app to finish buying Stars.</p></main>
<script>(function () {
  var body = document.body;
  var data = {
    title: body.getAttribute('data-title') || 'Payment',
    credentials: { type: 'telesrv_dev', form_id: body.getAttribute('data-form-id') || '' }
  };
  var sent = false;
  // Telegram Desktop, Android and iOS listen on TelegramWebviewProxy; the
  // web client frames the page and listens for postMessage.
  try {
    if (window.TelegramWebviewProxy && window.TelegramWebviewProxy.postEvent) {
      window.TelegramWebviewProxy.postEvent('payment_form_submit', JSON.stringify(data));
      sent = true;
    }
  } catch (e) { /* not in an app WebView */ }
  try {
    if (window.parent && window.parent !== window) {
      window.parent.postMessage(JSON.stringify({ eventType: 'payment_form_submit', eventData: data }), '*');
      sent = true;
    }
  } catch (e) { /* not framed */ }
  if (sent) {
    document.getElementById('progress').hidden = true;
  }
  setTimeout(function () {
    document.getElementById('fallback').hidden = false;
  }, sent ? 4000 : 0);
})();</script></body></html>`))

func (h *handler) devStarsPage(w http.ResponseWriter, r *http.Request) {
	formID, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("form_id")), 10, 64)
	if err != nil || formID <= 0 {
		http.Error(w, "invalid payment form", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(h.appName)
	if name == "" {
		name = "OperaGram"
	}
	hdr := w.Header()
	// No X-Frame-Options: the web client embeds this page in an iframe. The
	// CSP limits framing to this server and the web client, like the crypto
	// checkout's hand-off page.
	ancestors := "'self'"
	for _, raw := range []string{h.publicBaseURL, h.webBaseURL} {
		if origin := urlOrigin(raw); origin != "" && !strings.Contains(ancestors, origin) {
			ancestors += " " + origin
		}
	}
	hdr.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors "+ancestors)
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("Content-Type", "text/html; charset=utf-8")
	_ = devStarsTemplate.Execute(w, struct {
		AppName string
		Title   string
		FormID  int64
	}{AppName: name, Title: name + " Stars", FormID: formID})
}

// urlOrigin returns scheme://host for an absolute URL, or "".
func urlOrigin(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
