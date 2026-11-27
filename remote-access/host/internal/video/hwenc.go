package video

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"ryadom/host/internal/ffbin"
	"ryadom/host/internal/logx"
)

// Cached live-path encoder. Probed once per process, not per frame.
type encSel struct {
	name     string
	vaapiDev string
	build    func(input []string, dw, dh, fps int) []string
}

var (
	encOnce   sync.Once
	encPicked encSel
)

func pickEncoder() encSel {
	encOnce.Do(func() {
		encPicked = probeEncoders()
		logx.Line("видео: кодировщик %s", encPicked.name)
	})
	return encPicked
}

func finishGrab(input []string, dw, dh, fps int) []string {
	return pickEncoder().build(input, dw, dh, fps)
}

// gopFrames is one IDR about every two seconds. Each access unit is sent
// whole over TCP, so a full frame twice a second only inflates the stream.
// The client can still ask for an extra IDR.
func gopFrames(fps int) string {
	if fps < 1 {
		fps = 24
	}
	n := fps * 2
	if n < 8 {
		n = 8
	}
	return strconv.Itoa(n)
}

func x264Build(input []string, dw, dh, fps int) []string {
	return concat(input, []string{
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", dw, dh),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-profile:v", "baseline",
		"-pix_fmt", "yuv420p", "-threads", "1",
		"-bf", "0", "-g", gopFrames(fps), "-keyint_min", gopFrames(fps),
		"-x264-params", "repeat-headers=1:aud=1:bframes=0:sync-lookahead=0:rc-lookahead=0:sliced-threads=0:nal-hrd=none",
		"-flags", "low_delay", "-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	})
}

func nvencBuild(input []string, dw, dh, fps int) []string {
	return concat(input, []string{
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", dw, dh),
		"-pix_fmt", "yuv420p",
		"-c:v", "h264_nvenc",
		"-preset", "p1", "-tune", "ull",
		"-profile:v", "baseline",
		"-bf", "0", "-g", gopFrames(fps), "-keyint_min", gopFrames(fps),
		"-zerolatency", "1", "-delay", "0",
		"-aud", "1",
		"-bsf:v", "dump_extra=freq=keyframe",
		"-flags", "low_delay", "-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	})
}

func qsvBuild(input []string, dw, dh, fps int) []string {
	return concat(input, []string{
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear,format=nv12", dw, dh),
		"-c:v", "h264_qsv",
		"-preset", "veryfast",
		"-profile:v", "baseline",
		"-bf", "0", "-g", gopFrames(fps), "-keyint_min", gopFrames(fps),
		"-look_ahead", "0", "-async_depth", "1",
		"-repeat_pps", "1",
		"-bsf:v", "dump_extra=freq=keyframe,h264_metadata=aud=insert",
		"-flags", "low_delay", "-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	})
}

func amfBuild(input []string, dw, dh, fps int) []string {
	return concat(input, []string{
		"-an",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", dw, dh),
		"-pix_fmt", "yuv420p",
		"-c:v", "h264_amf",
		"-usage", "ultralowlatency",
		"-profile:v", "constrained_baseline",
		"-quality", "speed",
		"-bf", "0", "-g", gopFrames(fps), "-keyint_min", gopFrames(fps),
		"-bsf:v", "dump_extra=freq=keyframe,h264_metadata=aud=insert",
		"-flags", "low_delay", "-flush_packets", "1",
		"-muxdelay", "0", "-muxpreload", "0",
		"-f", "h264", "pipe:1",
	})
}

func vaapiBuild(dev string) func([]string, int, int, int) []string {
	return func(input []string, dw, dh, fps int) []string {
		head := []string{
			"-hide_banner", "-loglevel", "error",
			"-vaapi_device", dev,
			"-fflags", "nobuffer",
		}
		// input already starts with hide_banner; drop that prefix.
		rest := stripGlobalHead(input)
		return concat(head, rest, []string{
			"-an",
			"-vf", fmt.Sprintf("hwupload,scale_vaapi=w=%d:h=%d:format=nv12:mode=hq:out_range=limited", dw, dh),
			"-c:v", "h264_vaapi",
			"-profile:v", "constrained_baseline",
			"-bf", "0", "-g", gopFrames(fps), "-keyint_min", gopFrames(fps),
			"-async_depth", "1",
			"-rc_mode", "CQP", "-qp", "14", "-quality", "0",
			"-sei", "0",
			"-bsf:v", "dump_extra=freq=keyframe,h264_metadata=aud=insert",
			"-flags", "low_delay", "-flush_packets", "1",
			"-muxdelay", "0", "-muxpreload", "0",
			"-f", "h264", "pipe:1",
		})
	}
}

func stripGlobalHead(input []string) []string {
	out := input
	for len(out) >= 2 {
		switch out[0] {
		case "-hide_banner":
			out = out[1:]
		case "-loglevel":
			out = out[2:]
		case "-fflags":
			out = out[2:]
		default:
			return out
		}
	}
	return out
}

func concat(parts ...[]string) []string {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]string, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func probeLavfiInput() []string {
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=black:s=320x180:r=24:d=0.5,format=bgr0",
	}
}

func probeOK(args []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffbin.Path(), args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil && stdout.Len() == 0 {
		return false
	}
	return idrHasSPSPPS(stdout.Bytes())
}

func idrHasSPSPPS(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	for _, au := range SplitAccessUnits(buf) {
		if HasNAL(au, NALIDR) && HasNAL(au, NALSPS) && HasNAL(au, NALPPS) {
			return true
		}
	}
	return HasNAL(buf, NALIDR) && HasNAL(buf, NALSPS) && HasNAL(buf, NALPPS)
}
