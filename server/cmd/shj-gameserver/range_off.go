//go:build !shjrange

package main

import (
	"context"
	"io"
)

// rangeBuild is false in the build make build and make deploy produce.
const rangeBuild = false

// runRange refuses: this build has no local range (storage.go).
func runRange(context.Context, func(string) string, io.Writer) error { return errNoRangeBuild }
