package engo_test

import (
	"strings"
	"testing"

	"github.com/sabtain05/engo/pkg/engo"
)

func TestDOMImperativeAPIs(t *testing.T) {
	src := `
		use "dom".