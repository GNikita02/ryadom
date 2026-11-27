//go:build !windows

package video

import "testing"

func TestSortRenderIntelFirst(t *testing.T) {
	in := []renderDev{
		{Path: "/dev/dri/renderD128", Vendor: 0x10de},
		{Path: "/dev/dri/renderD129", Vendor: 0x8086},
	}
	out := sortRender(in)
	if out[0].Path != "/dev/dri/renderD129" || out[0].Vendor != 0x8086 {
		t.Fatalf("intel should be first: %+v", out)
	}
	if out[1].Path != "/dev/dri/renderD128" {
		t.Fatalf("nvidia should be second: %+v", out)
	}
}

func TestListRenderNodesDiscoversIntel(t *testing.T) {
	nodes := listRenderNodes()
	if len(nodes) == 0 {
		t.Skip("no /dev/dri render nodes")
	}
	if nodes[0].Vendor != 0x8086 {
		for _, n := range nodes {
			if n.Vendor == 0x8086 {
				t.Fatalf("intel render node not first: %+v", nodes)
			}
		}
	}
}
