package domain

import "golang.org/x/sys/windows"

// shortPath is the 8.3 spelling of an existing path, "" when it has none
// (a volume can have them turned off: Windows then answers the long one).
func shortPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return ""
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetShortPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || int(n) >= len(buf) {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
