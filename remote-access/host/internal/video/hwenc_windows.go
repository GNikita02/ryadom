//go:build windows

package video

func probeEncoders() encSel {
	if probeOK(nvencBuild(probeLavfiInput(), 320, 180, 24)) {
		return encSel{name: "h264_nvenc", build: nvencBuild}
	}
	if probeOK(qsvBuild(probeLavfiInput(), 320, 180, 24)) {
		return encSel{name: "h264_qsv", build: qsvBuild}
	}
	if probeOK(amfBuild(probeLavfiInput(), 320, 180, 24)) {
		return encSel{name: "h264_amf", build: amfBuild}
	}
	return encSel{name: "libx264", build: x264Build}
}
