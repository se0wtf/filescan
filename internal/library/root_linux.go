//go:build linux

package library

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func Inspect(path string) (Root, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Root{}, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Root{}, err
	}
	fd, err := unix.Open(real, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return Root{}, err
	}
	defer unix.Close(fd)
	st, err := statFD(fd)
	if err != nil {
		return Root{}, err
	}
	var fs unix.Statfs_t
	if err = unix.Fstatfs(fd, &fs); err != nil {
		return Root{}, err
	}
	key := fmt.Sprintf("%x:%x", fs.Type, fs.Fsid.Val)
	if fs.Fsid.Val == [2]int32{} {
		key += fmt.Sprintf(":%d:%d", st.devMajor, st.devMinor)
	}
	rel, err := mountPath(real, st.MountID)
	if err != nil {
		return Root{}, err
	}
	return Root{real, key, rel, st.Inode, st.MountID}, nil
}

// Linux mountinfo escapes the four characters below as octal sequences.
var unescape = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, "\\")

func mountPath(path string, id uint64) (string, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	prefix := strconv.FormatUint(id, 10) + " "
	for lines.Scan() {
		if !strings.HasPrefix(lines.Text(), prefix) {
			continue
		}
		fields := strings.SplitN(lines.Text(), " ", 6)
		if len(fields) != 6 {
			break
		}
		sub, err := filepath.Rel(unescape.Replace(fields[4]), path)
		if err != nil || !filepath.IsLocal(sub) {
			break
		}
		return filepath.Join(unescape.Replace(fields[3]), sub), nil
	}
	if err := lines.Err(); err != nil {
		return "", err
	}
	return "", errors.New("cannot establish filesystem mount identity")
}

// statFDLinux holds the raw statx result plus device numbers for FS key fallback.
type statFDLinux struct {
	FileInfo
	devMajor uint32
	devMinor uint32
}

// StatFD returns platform-neutral file metadata from a descriptor.
func StatFD(fd int) (FileInfo, error) {
	st, err := statFD(fd)
	return st.FileInfo, err
}

// PathForFD returns the absolute path for a file descriptor.
func PathForFD(fd int) (string, error) {
	return os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
}

func statFD(fd int) (statFDLinux, error) {
	var raw unix.Statx_t
	var result statFDLinux
	err := unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BASIC_STATS|unix.STATX_BTIME|unix.STATX_MNT_ID, &raw)
	if err != nil {
		return result, err
	}
	if raw.Mnt_id == 0 {
		data, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
		if err != nil {
			return result, err
		}
		found := false
		for line := range strings.SplitSeq(string(data), "\n") {
			if value, ok := strings.CutPrefix(line, "mnt_id:"); ok {
				raw.Mnt_id, err = strconv.ParseUint(strings.TrimSpace(value), 10, 64)
				if err == nil && raw.Mnt_id != 0 {
					found = true
				}
				break
			}
		}
		if !found {
			return result, errors.New("no mount identity for descriptor")
		}
	}
	result.Inode = raw.Ino
	result.MountID = raw.Mnt_id
	result.Mode = uint32(raw.Mode)
	result.Size = raw.Size
	result.Mtime = time.Unix(raw.Mtime.Sec, int64(raw.Mtime.Nsec)).UTC()
	result.Ctime = time.Unix(raw.Ctime.Sec, int64(raw.Ctime.Nsec)).UTC()
	if raw.Mask&unix.STATX_BTIME != 0 {
		b := time.Unix(raw.Btime.Sec, int64(raw.Btime.Nsec)).UTC()
		result.Btime = &b
	}
	result.devMajor = raw.Dev_major
	result.devMinor = raw.Dev_minor
	return result, nil
}
