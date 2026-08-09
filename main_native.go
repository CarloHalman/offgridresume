//go:build !js

package main

// The application is the WASM binary; this is the verification harness's way in. It runs the
// same router, the same templates and the same renderer against a document on disk, with no
// browser involved, so a pane's HTML and a template's PDF can be diffed from a shell script.
//
//	offgridresume html   demo.json /?tab=skills   > pane.html
//	offgridresume pdf    demo.json double         > out.pdf
//	offgridresume post   demo.json /entries/skills 'name=Welding'  > document.json
//
// It is not shipped and it is not a server. Nothing here can reach the network.

import (
	"fmt"
	"os"

	"offgridresume/internal/resume"
	"offgridresume/internal/web"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: offgridresume html|pdf|post <document.json> <arg> [body]")
	os.Exit(2)
}

func main() {
	if len(os.Args) < 4 {
		usage()
	}
	raw, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	db, err := resume.LoadStore(raw)
	if err != nil {
		fmt.Fprintln(os.Stderr, "document:", err)
		os.Exit(1)
	}
	mux := resume.Routes(db)

	run := func(method, url, body string) *web.Response {
		r := web.NewRequest(method, url, body)
		r.Header.Set("X-Requested-With", "harness")
		w := web.NewResponse()
		mux.ServeHTTP(w, r)
		return w
	}

	switch os.Args[1] {
	case "html":
		w := run("GET", os.Args[3], "")
		if w.Code >= 400 {
			fmt.Fprintln(os.Stderr, w.Code, w.Text())
			os.Exit(1)
		}
		os.Stdout.Write(w.Body.Bytes())
	case "pdf":
		// The template is named rather than read from settings, so one document renders all
		// three without being edited between runs.
		data, err := resume.Load(db, "")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(os.Args) > 4 && os.Args[4] == "nophoto" {
			data.ShowPhoto = false
		}
		pdf, err := resume.Render(data, os.Args[3])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := pdf.Output(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "post":
		body := ""
		if len(os.Args) > 4 {
			body = os.Args[4]
		}
		w := run("POST", os.Args[3], body)
		if w.Code >= 400 {
			fmt.Fprintln(os.Stderr, w.Code, w.Text())
			os.Exit(1)
		}
		os.Stdout.Write(db.Dump())
	default:
		usage()
	}
}
