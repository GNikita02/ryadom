//go:build windows

package video

import (
	"fmt"
	"image"
	"strconv"
)

func grabArgs(rect image.Rectangle, dw, dh, fps int) []string {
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
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", dw, dh),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-profile:v", "baseline",
		"-pix_fmt", "yuv420p", "-threads", "1",
		"-bf", "0", "-g", "240", "-keyint_min", "24",
		"-x264-params", "repeat-headers=1:aud=1:bframes=0:sync-lookahead=0:rc-lookahead=0:sliced-threads=0:nal-hrd=none",
		"-flags", "low_delay", "-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	}
}
