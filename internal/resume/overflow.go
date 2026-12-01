package resume

import (
	"encoding/json"

	"offgridresume/internal/web"
)

// overflowOf draws the resume the way the preview does and returns the names of the side column
// items that did not fit on the page. resumeID "" is the live preview.
func overflowOf(db *Store, resumeID string) ([]string, error) {
	tmpl := getSetting(db, "default_template")
	if resumeID != "" {
		resume := db.row("resumes", resumeID)
		if resume == nil {
			return nil, errNoVersion
		}
		tmpl = resume["template"]
	}
	data, err := Load(db, resumeID)
	if err != nil {
		return nil, err
	}
	_, unfit, err := renderReport(data, tmpl)
	if unfit == nil {
		unfit = []string{}
	}
	return unfit, err
}

// answerOverflow writes overflowOf as JSON.
func answerOverflow(w *web.Response, db *Store, resumeID string) {
	unfit, err := overflowOf(db, resumeID)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(unfit)
}
