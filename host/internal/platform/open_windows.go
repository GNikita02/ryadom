//go:build windows

package platform

func Open() (Input, error) {
	return OpenWin()
}
