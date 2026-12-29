package classic

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
)

// overflowGroup is what a sandbox such as Flatpak shows for a group that it
// does not know. Its name does not help a person.
const overflowGroup = 65534

// portGroup returns the name of the group that owns a port, or an empty text.
func portGroup(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Gid == overflowGroup {
		return ""
	}
	group, err := user.LookupGroupId(strconv.FormatUint(uint64(stat.Gid), 10))
	if err != nil {
		return ""
	}
	return group.Name
}
