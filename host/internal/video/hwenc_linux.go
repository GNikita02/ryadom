//go:build !windows

package video

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type renderDev struct {
	Path   string
	Vendor int
}

func probeEncoders() encSel {
	for _, d := range listRenderNodes() {
		build := vaapiBuild(d.Path)
		if probeOK(build(probeLavfiInput(), 320, 180, 24)) {
			name := "h264_vaapi " + d.Path
			if d.Vendor == 0x8086 {
				name += " (intel)"
			}
			return encSel{name: name, vaapiDev: d.Path, build: build}
		}
	}
	if probeOK(nvencBuild(probeLavfiInput(), 320, 180, 24)) {
		return encSel{name: "h264_nvenc", build: nvencBuild}
	}
	return encSel{name: "libx264", build: x264Build}
}

func listRenderNodes() []renderDev {
	ents, err := os.ReadDir("/dev/dri")
	if err != nil {
		return nil
	}
	var out []renderDev
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(name, "renderD") {
			continue
		}
		out = append(out, renderDev{
			Path:   filepath.Join("/dev/dri", name),
			Vendor: drmVendor(name),
		})
	}
	return sortRender(out)
}

func drmVendor(renderName string) int {
	b, err := os.ReadFile(filepath.Join("/sys/class/drm", renderName, "device/vendor"))
	if err != nil {
		return 0
	}
	s := strings.TrimSpace(string(b))
	n, err := strconv.ParseInt(s, 0, 0)
	if err != nil {
		return 0
	}
	return int(n)
}

func sortRender(in []renderDev) []renderDev {
	out := append([]renderDev(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		ii, jj := out[i].Vendor == 0x8086, out[j].Vendor == 0x8086
		if ii != jj {
			return ii
		}
		return out[i].Path < out[j].Path
	})
	return out
}
