//go:build !windows

package video

import (
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"
)

func grabArgs(rect image.Rectangle, dw, dh, fps int) []string {
	return finishGrab(grabInput(rect, fps), dw, dh, fps)
}

func grabInput(rect image.Rectangle, fps int) []string {
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-fflags", "nobuffer",
		"-f", "x11grab",
		"-draw_mouse", "0",
		"-framerate", strconv.Itoa(fps),
		"-video_size", fmt.Sprintf("%dx%d", rect.Dx(), rect.Dy()),
		"-i", x11Spec(rect),
	}
}

func x11Spec(rect image.Rectangle) string {
	disp := os.Getenv("DISPLAY")
	if disp == "" {
		disp = ":0"
	}
	if i := strings.LastIndex(disp, ":"); i >= 0 {
		if !strings.Contains(disp[i:], ".") {
			disp += ".0"
		}
	} else if !strings.Contains(disp, ".") {
		disp += ".0"
	}
	return fmt.Sprintf("%s%+d,%d", disp, rect.Min.X, rect.Min.Y)
}
