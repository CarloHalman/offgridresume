package main

// The request shim. CV Index is a hypermedia app: every action in the editor is a
// <form method="post" action="/entries/skills">, and app.js intercepts the submit. So the
// port keeps the route table and the handler bodies and replaces only the transport.
//
// net/http would have done this literally, ServeMux and all, and it was measured first:
// importing it costs 1.07MB gzipped in the WASM bundle (1.67MB to 2.74MB for the same probe),
// because http.DefaultTransport is a package-level var and drags crypto/tls in whether or not
// a single request is ever sent. The plan's budget is 2 to 2.5MB gzipped for the whole
// application, fpdf and x/image included, so net/http is out and this file is the ~150 lines
// that replace it. net/url stays: it is cheap and it is what the handlers actually use.
//
// What a handler sees, and what it costs to port one:
//
//	http.ResponseWriter  ->  *Response      w.Header().Set, w.Write, w.WriteHeader unchanged
//	*http.Request        ->  *Request       r.FormValue, r.PathValue, r.ParseForm, r.URL
//	http.Error           ->  httpError      same three arguments
//	http.Redirect        ->  httpRedirect   same four
//	http.NotFound        ->  httpNotFound   same two
//	http.StatusSeeOther  ->  StatusSeeOther
//
// That is the whole of it. Nothing else in a handler body changes.

import (
	"bytes"
	"net/url"
	"strings"
)

// Status codes and methods, spelled the way the handlers already spell them.
const (
	StatusNoContent           = 204
	StatusMovedPermanently    = 301
	StatusSeeOther            = 303
	StatusBadRequest          = 400
	StatusNotFound            = 404
	StatusInternalServerError = 500

	MethodPost = "POST"
)

// Header is the subset of http.Header the handlers touch. A plain map rather than
// map[string][]string: no handler here sets a header twice.
type Header map[string]string

func (h Header) Get(key string) string { return h[key] }
func (h Header) Set(key, value string) { h[key] = value }

// Request is what a handler reads. It is built by the JS bridge from a URL and a form body,
// both of which the templates already write; nothing in the templates knows it is not HTTP.
type Request struct {
	Method string
	URL    *url.URL
	Header Header

	Form url.Values // nil until ParseForm

	body     string
	pathVals map[string]string
}

// NewRequest builds a request from the same URL a <form action> carries and an
// application/x-www-form-urlencoded body, which is exactly what app.js already posts
// (URLSearchParams, not FormData: see the comment at its submit handler).
func NewRequest(method, target, body string) *Request {
	u, err := url.Parse(target)
	if err != nil {
		u = &url.URL{Path: target}
	}
	return &Request{Method: method, URL: u, Header: Header{}, body: body,
		pathVals: map[string]string{}}
}

// ParseForm reads the body into r.Form, then merges the query string in, the way net/http
// does: a body value wins, a query-only value is still visible to FormValue.
func (r *Request) ParseForm() error {
	if r.Form != nil {
		return nil
	}
	form, err := url.ParseQuery(r.body)
	if err != nil {
		form = url.Values{}
	}
	for k, vs := range r.URL.Query() {
		form[k] = append(form[k], vs...)
	}
	r.Form = form
	return err
}

// FormValue parses on first use, as net/http's does, so a handler that never calls
// ParseForm still reads its fields.
func (r *Request) FormValue(key string) string {
	r.ParseForm()
	return r.Form.Get(key)
}

// PathValue returns a {wildcard} captured from the route pattern.
func (r *Request) PathValue(name string) string { return r.pathVals[name] }

// Response collects what a handler writes. The JS bridge reads Code and Body back out.
type Response struct {
	Code   int
	Body   bytes.Buffer
	header Header

	wroteHeader bool
}

func NewResponse() *Response { return &Response{Code: 200, header: Header{}} }

func (w *Response) Header() Header { return w.header }

func (w *Response) WriteHeader(code int) {
	if w.wroteHeader {
		return // first status wins, as net/http does
	}
	w.Code, w.wroteHeader = code, true
}

func (w *Response) Write(p []byte) (int, error) {
	w.wroteHeader = true
	return w.Body.Write(p)
}

// Text is the body as a string, which is what every caller on the JS side wants.
func (w *Response) Text() string { return w.Body.String() }

// httpError, httpRedirect and httpNotFound stand in for the three net/http helpers the
// handlers call. Same arguments, same effect on the response.
func httpError(w *Response, msg string, code int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	w.Write([]byte(msg + "\n"))
}

// httpRedirect records the destination rather than following it. app.js reads the editor
// back itself after a write, so nothing here ever needs to act on a Location; the header is
// kept because it is the handler's answer to "where did that leave me", and the bridge
// hands it to JS for the one case that does navigate.
func httpRedirect(w *Response, r *Request, to string, code int) {
	w.Header().Set("Location", to)
	w.WriteHeader(code)
}

func httpNotFound(w *Response, r *Request) { httpError(w, "404 page not found", StatusNotFound) }

// ---------- the router ----------

// Mux is Go 1.22's ServeMux pattern syntax, reduced to what the 25 routes use: a method, a
// path of literal segments and {name} wildcards, and "/{$}" for the root. Keeping the syntax
// identical is what lets every mux.HandleFunc line be copied across as it stands.
type Mux struct{ routes []route }

type route struct {
	method  string
	segs    []string // "" entries in wild mark a literal
	wild    []string // wildcard name per segment, "" when the segment is a literal
	exact   bool     // pattern ended in {$}
	score   int      // literal segments, so the most specific pattern wins
	handler func(*Response, *Request)
}

func NewMux() *Mux { return &Mux{} }

// HandleFunc registers "METHOD /path/{wildcard}".
func (m *Mux) HandleFunc(pattern string, h func(*Response, *Request)) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = "", pattern
	}
	rt := route{method: method, handler: h}
	for _, seg := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		switch {
		case seg == "{$}":
			rt.exact = true
		case strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}"):
			rt.segs = append(rt.segs, "")
			rt.wild = append(rt.wild, seg[1:len(seg)-1])
		default:
			rt.segs = append(rt.segs, seg)
			rt.wild = append(rt.wild, "")
			rt.score++
		}
	}
	m.routes = append(m.routes, rt)
}

// ServeHTTP dispatches to the most specific matching route, counting literal segments, which
// is the part of ServeMux's precedence rule these patterns actually depend on: /entries/-
// {table}/reorder must win over nothing else, but /saved/{id} and /saved/{id}/pdf must not
// shadow each other.
func (m *Mux) ServeHTTP(w *Response, r *Request) {
	segs := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	best := -1
	for i, rt := range m.routes {
		if rt.method != "" && rt.method != r.Method {
			continue
		}
		if rt.exact {
			if r.URL.Path == "/" && (best < 0 || rt.score >= m.routes[best].score) {
				best = i
			}
			continue
		}
		if len(rt.segs) != len(segs) {
			continue
		}
		match := true
		for j, s := range rt.segs {
			if s != "" && s != segs[j] {
				match = false
				break
			}
		}
		if match && (best < 0 || rt.score > m.routes[best].score) {
			best = i
		}
	}
	if best < 0 {
		httpNotFound(w, r)
		return
	}
	rt := m.routes[best]
	for j, name := range rt.wild {
		if name != "" {
			r.pathVals[name] = segs[j]
		}
	}
	rt.handler(w, r)
}
