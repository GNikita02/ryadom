//go:build !windows

package audio

import "testing"

func TestMonitorReadsPCM(t *testing.T) {
	dev, err := MonitorDevice()
	if err != nil {
		t.Skip(err)
	}
	cap, err := Start(dev)
	if err != nil {
		t.Fatal(err)
	}
	defer cap.Close()
	buf := make([]byte, FrameBytes)
	if err := cap.Read(buf); err != nil {
		t.Fatal(err)
	}
}
