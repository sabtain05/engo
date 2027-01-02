package stdlib

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/sabtain05/engo/internal/object"
)

const maxJSONDepth = 64

func fnJSONParse(args ...object.Object) (object.Object, error) {
