//go:build js && wasm

package main

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall/js"