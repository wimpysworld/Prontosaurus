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

// portGroup returns the name of the group that owns a port. It returns an empty
// text when that group does not give access, or when the path is not a port. A
// disk also has a group, and nobody must join that one for a wrong path.
func portGroup(path string) string {
	info, err := os.Stat(path)
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || info.Mode()&0o060 != 0o060 {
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
