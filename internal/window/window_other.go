//go:build !darwin

package window

import "errors"

var errUnsupported = errors.New("auto-click 目前仅支持 macOS")

func List() ([]Info, error) { return nil, errUnsupported }

func DisplayBounds(uint32) (Rect, error) { return Rect{}, errUnsupported }
