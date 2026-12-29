//go:build !linux

package ng

import "errors"

func connect(Device, description) (stream, error) { return nil, errors.ErrUnsupported }
