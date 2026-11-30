package resume

import (
	"strings"
	"testing"
)

// The job dialog leads with the role.
func TestJobDialogRoleFirst(t *testing.T) {
	db := NewStore()
	html := ask(db, "GET", "/?tab=experiences", "").Text()
	add := html[strings.Index(html, `id="add-experiences"`):]
	add = add[:strings.Index(add, "</dialog>")]
	role, org := strings.Index(add, `name="role"`), strings.Index(add, `name="org"`)
	if role < 0 || org < 0 || role > org {
		t.Fatalf("role must come above employer: role at %d, org at %d", role, org)
	}
}
