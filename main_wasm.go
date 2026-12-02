//go:build js && wasm

package main

// The JS to WASM surface. A handful of functions, and they mimic the HTTP contract rather than
// inventing a new one: resumeGet and resumePost take the same URLs the templates already write into
// their form actions, and return what the handlers already return. That is what lets
// app.gohtml stay byte-identical and app.js change in eight places instead of everywhere.
//
// Keeping the surface this small is also a debugging decision. Go WASM stack traces are worse
// than JS ones, so when something breaks, which side it broke on has to be obvious.

import (
	"fmt"
	"syscall/js"

	"offgridresume/internal/resume"
	"offgridresume/internal/web"
)

var (
	store *resume.Store
	mux   *web.Mux
)

// use swaps in a document and rebuilds the routes against it, so every handler closure sees
// the store that is actually loaded.
func use(s *resume.Store) {
	store = s
	mux = resume.Routes(store)
}

// do runs one request through the router, exactly as ListenAndServe would have.
func do(method, url, body string) *web.Response {
	r := web.NewRequest(method, url, body)
	// back() answers a call from the page with an empty 204 rather than a redirect, and tells
	// the two apart by this header.
	r.Header.Set("X-Requested-With", "resumePost")
	w := web.NewResponse()
	mux.ServeHTTP(w, r)
	return w
}

func bytesToJS(b []byte) js.Value {
	out := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(out, b)
	return out
}

// fn hands a function to the page. A panic inside one would end the Go program, and with it
// every later call, until a reload that may panic again on the same document. So a panic is
// caught here: the page is told what went wrong through resumeFailed, and the call answers
// failed, the way that function answers a failure.
func fn(failed any, f func(args []js.Value) any) js.Func {
	return js.FuncOf(func(this js.Value, args []js.Value) (out any) {
		defer func() {
			if r := recover(); r != nil {
				msg := fmt.Sprint(r)
				js.Global().Get("console").Call("error", "go:", msg)
				if tell := js.Global().Get("resumeFailed"); tell.Type() == js.TypeFunction {
					tell.Invoke(msg)
				}
				out = failed
				if f, ok := failed.(func(string) any); ok {
					out = f(msg)
				}
			}
		}()
		return f(args)
	})
}

// refused is how resumeLoad and resumeCheck answer a failure: in words.
func refused(msg string) any { return "something went wrong: " + msg }

func main() {
	use(resume.NewStore())

	// resumeLoad hands the stored document to Go before the first pane is rendered. resume.Load is not
	// one of the five: it happens once, at startup, from whatever IndexedDB holds. The document is
	// parsed first and swapped in only when that worked, so a text that fails leaves the document
	// that is loaded where it was. A true second argument is an import: the text must then be an
	// export, not just any text, and an empty one is refused too.
	js.Global().Set("resumeLoad", fn(refused, func(args []js.Value) any {
		load := resume.LoadStore
		if len(args) > 1 && args[1].Truthy() {
			load = resume.LoadExport
		}
		s, err := load([]byte(args[0].String()))
		if err != nil {
			return err.Error()
		}
		use(s)
		return ""
	}))

	// resumeCheck reads a file picked to import without swapping it in, so the page can ask
	// before anything is replaced. It answers what resumeLoad would: "" or why it was refused.
	js.Global().Set("resumeCheck", fn(refused, func(args []js.Value) any {
		if _, err := resume.LoadExport([]byte(args[0].String())); err != nil {
			return err.Error()
		}
		return ""
	}))

	// resumeGet replaces fetch(url, {headers:{'X-Pane':'editor'}}) and returns the HTML, or ""
	// when drawing it failed.
	js.Global().Set("resumeGet", fn("", func(args []js.Value) any {
		return do("GET", args[0].String(), "").Text()
	}))

	// resumePost replaces fetch(url, {method:'POST', body}). ok is what res.ok was, text is what
	// res.text() gave: HTML, an error string for a 400, or JSON for export and generate.
	js.Global().Set("resumePost", fn(func(msg string) any {
		return map[string]any{"ok": false, "status": 500, "text": "Something went wrong, so this was not done: " + msg, "location": ""}
	}, func(args []js.Value) any {
		w := do("POST", args[0].String(), args[1].String())
		return map[string]any{
			"ok":       w.Code >= 200 && w.Code < 400,
			"status":   w.Code,
			"text":     w.Text(),
			"location": w.Header().Get("Location"),
		}
	}))

	// resumePDF replaces GET /pdf and GET /saved/{id}/pdf. The bytes become a blob URL on the JS
	// side and go straight into the <object>, which is faster than today because the HTTP
	// round trip disappears.
	js.Global().Set("resumePDF", fn(js.Null(), func(args []js.Value) any {
		url := "/pdf"
		if id := args[0].String(); id != "" && id != "undefined" {
			url = "/saved/" + id + "/pdf"
		}
		w := do("GET", url, "")
		if w.Code != 200 {
			return js.Null()
		}
		return bytesToJS(w.Body.Bytes())
	}))

	// resumePhoto replaces GET /photo.
	js.Global().Set("resumePhoto", fn(js.Null(), func(args []js.Value) any {
		return bytesToJS(do("GET", "/photo", "").Body.Bytes())
	}))

	// resumeDump serialises for IndexedDB and for the export file. The export is the real save:
	// Safari deletes IndexedDB after seven days without a visit, so the file the user owns is
	// the durable copy and the browser's own store is the working one.
	js.Global().Set("resumeDump", fn(js.Null(), func(args []js.Value) any {
		return string(store.Dump())
	}))

	// resumeNote answers, once, what the last load had to leave out, or "": a picture that could
	// not be read is left out of a document that otherwise loads.
	js.Global().Set("resumeNote", fn("", func(args []js.Value) any {
		note := store.Note
		store.Note = ""
		return note
	}))

	// Tell the page the runtime is up. Everything before this point is a blank screen.
	if ready := js.Global().Get("resumeReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {} // the exported functions are the program; main must not return
}
