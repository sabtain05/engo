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