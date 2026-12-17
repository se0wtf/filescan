// Package library identifies filesystem roots without placing markers on disk.
package library

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Relative is measured from the filesystem root, including the source
// subdirectory of a bind mount. MountID is only valid for this scan.
type Root struct {
	Path     string `json:"path"`
	FS       string `json:"filesystem"`
	Relative string `json:"relative"`
	Inode    uint64 `json:"inode,string"`
	MountID  uint64 `json:"mount_id"`
}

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
	st, err := StatFD(fd)
	if err != nil {
		return Root{}, err
	}
	var fs unix.Statfs_t
	if err = unix.Fstatfs(fd, &fs); err != nil {
		return Root{}, err
	}
	key := fmt.Sprintf("%x:%x", fs.Type, fs.Fsid.Val)
	if fs.Fsid.Val == [2]int32{} {
		key += fmt.Sprintf(":%d:%d", st.Dev_major, st.Dev_minor)
	}
	rel, err := mountPath(real, st.Mnt_id)
	if err != nil {
		return Root{}, err
	}
	return Root{real, key, rel, st.Ino, st.Mnt_id}, nil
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

func (r Root) Check() error {
	now, err := Inspect(r.Path)
	if err != nil {
		return err
	}
	if now != r {
		return errors.New("root or mount changed during scan")
	}
	return nil
}

func Within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}
func (r Root) Contains(other Root) bool {
	return Within(r.Path, other.Path) || (r.FS == other.FS && (r.Inode == other.Inode || Within(r.Relative, other.Relative)))
}

// CoversOutput also checks a bind-mounted alias of an existing parent.
func (r Root) CoversOutput(path string) (bool, error) {
	if Within(r.Path, path) {
		return true, nil
	}
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		dir, err := Inspect(parent)
		if err == nil {
			return r.Contains(dir), nil
		}
		if !errors.Is(err, os.ErrNotExist) || parent == "/" {
			return false, err
		}
	}
}

// StatFD uses the descriptor's kernel mount ID on systems where statx
// omits the field. Comparing device numbers alone would miss bind mounts.
func StatFD(fd int) (unix.Statx_t, error) {
	var st unix.Statx_t
	err := unix.Statx(fd, "", unix.AT_EMPTY_PATH, unix.STATX_BASIC_STATS|unix.STATX_BTIME|unix.STATX_MNT_ID, &st)
	if err != nil || st.Mnt_id != 0 {
		return st, err
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
	if err != nil {
		return st, err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, "mnt_id:"); ok {
			st.Mnt_id, err = strconv.ParseUint(strings.TrimSpace(value), 10, 64)
			if err == nil && st.Mnt_id != 0 {
				return st, nil
			}
			break
		}
	}
	return st, errors.New("no mount identity for descriptor")
}
