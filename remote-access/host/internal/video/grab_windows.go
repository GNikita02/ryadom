//go:build windows

package video

import (
	"fmt"
	"image"
	"strconv"
)

func grabArgs(rect image.Rectangle, dw, dh, fps int) []string {
	return finishGrab(grabInput(rect, fps), dw, dh, fps)
}

func grabInput(rect image.Rectangle, fps int) []string {
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-f", "gdigrab",
		"-draw_mouse", "0",
		"-framerate", strconv.Itoa(fps),
		"-offset_x", strconv.Itoa(rect.Min.X),
		"-offset_y", strconv.Itoa(rect.Min.Y),
		"-video_size", fmt.Sprintf("%dx%d", rect.Dx(), rect.Dy()),
		"-i", "desktop",
	}
}
