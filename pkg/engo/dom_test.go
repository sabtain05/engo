package engo_test

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/pkg/engo"
)

func TestDOMImperativeAPIs(t *testing.T) {
	src := `
		use "dom".
		call dom.set_title with "Engo UI".
		create variable named box set to call dom.create with "section".
		call dom.set_attr with box and "id" and "panel".
		call dom.add_class with box and "card".
		call dom.add_class with box and "active".
		call dom.remove_class with box and "active".