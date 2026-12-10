//go:build !darwin && !linux

package shim

import "errors"

// exchange is not available here; placeCore moves the old folder aside instead.
func exchange(_, _ string) error { return errors.ErrUnsupported }
