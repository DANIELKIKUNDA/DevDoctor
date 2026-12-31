package studio

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

//go:embed i18n.js index.html app.js style.css legacy.html legacy.js
var assets embed.FS

type languageKey struct{}

func WithLanguage(ctx context.Context, lang string) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

func english(ctx context.Context) bool {
	return ctx.Value(languageKey{}) == "en"
}

func localized(en bool, french, englishText string) string {
	if en {
		return englishText
	}
	return french
}

// Serve binds only an ephemeral IPv4 loopback port. No writes to the candidate or execution of project scripts.
func Serve(ctx context.Context, s Snapshot, output io.Writer) error {
	return serveStudio(ctx, func(host, prefix string) http.Handler { return handler(s, host, prefix) }, output)
}

func serveStudio(ctx context.Context, makeHandler func(string, string) http.Handler, output io.Writer) error {
	return serveStudioAuto(ctx, makeHandler, output, nil)
}

func serveStudioAuto(ctx context.Context, makeHandler func(string, string) http.Handler, output io.Writer, open func(string) error) error {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer ln.Close()
	var secret [24]byte
	if _, e = rand.Read(secret[:]); e != nil {
		return e
	}
	prefix := "/" + hex.EncodeToString(secret[:]) + "/"
	host := ln.Addr().String()
	srv := &http.Server{Handler: makeHandler(host, prefix), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 105 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	url := "http://" + host + prefix
	if ctx.Value(planSessionKey{}) == true {
		if english(ctx) {
			url += "?lang=en"
		}
		fmt.Fprintf(output, "DevDoctor Studio · %s\nCtrl+C\n", url)
	} else if english(ctx) {
		url += "?lang=en"
		fmt.Fprintf(output, "DevDoctor Studio — open in your browser · %s\nStop with Ctrl+C. No project files will be modified.\n", url)
	} else {
		fmt.Fprintf(output, "DevDoctor Studio — ouvrir dans votre navigateur : %s\nArrêt : Ctrl+C. Aucun fichier du projet ne sera modifié.\n", url)
	}
	if open != nil {
		if err := open(url); err != nil {
			fmt.Fprintln(output, err.Error())
		}
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = srv.Close()
		case <-done:
		}
	}()
	e = srv.Serve(ln)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}

func validStudioPost(r *http.Request, host string) bool {
	return r.Method == "POST" && r.Header.Get("Origin") == "http://"+host && r.Header.Get("Content-Type") == "application/json"
}
func setStudioHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
}

func handler(s Snapshot, host, prefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setStudioHeaders(w)
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if path == "preview" || path == "quality-preview" {
			if !validStudioPost(r, host) {
				http.Error(w, "Forbidden", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
			var p Proposal
			var q QualityProposal
			var dest any = &p
			if path == "quality-preview" {
				dest = &q
			}
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if e := dec.Decode(dest); e != nil {
				http.Error(w, "Requête de configuration invalide", 400)
				return
			}
			if e := dec.Decode(new(any)); e != io.EOF {
				http.Error(w, "Requête de configuration invalide", 400)
				return
			}
			var preview any
			var e error
			if path == "quality-preview" {
				preview, e = s.ProposeQuality(q)
			} else {
				preview, e = s.Propose(p)
			}
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(preview)
			return
		}
		if r.Method != "GET" {
			http.Error(w, "Méthode non autorisée", 405)
			return
		}
		if path == "projects" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]projectLink{{Name: s.Project, URL: prefix, Current: true}})
			return
		}
		if path == "inventory" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(s)
			return
		}
		var mime string
		switch path {
		case "":
			path = "index.html"
			mime = "text/html; charset=utf-8"
		case "app.js", "i18n.js":
			mime = "text/javascript; charset=utf-8"
		case "style.css":
			mime = "text/css; charset=utf-8"
		case "archivo.woff2", "icon.svg":
			brandAsset(w, path)
			return
		default:
			http.NotFound(w, r)
			return
		}
		b, e := assets.ReadFile(path)
		if e != nil {
			http.Error(w, "Interface indisponible", 500)
			return
		}
		w.Header().Set("Content-Type", mime)
		_, _ = w.Write(b)
	})
}
