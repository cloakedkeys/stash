package fsutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// A file which only one user can read, in a directory that everyone can read.
func TestCopiesKeepPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	const everyone = "*S-1-1-0"
	icacls := func(args ...string) {
		out, err := exec.Command("icacls", args...).CombinedOutput()
		require.NoError(t, err, string(out))
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	require.NoError(t, err)

	icacls(dir, "/grant", everyone+":(OI)(CI)R")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0600))
	icacls(path, "/inheritance:r", "/grant:r", "*"+user.User.Sid.String()+":F")

	access := func(path string) []string {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		require.NoError(t, err)
		acl, _, err := sd.DACL()
		require.NoError(t, err)
		var ret []string
		for i := range uint32(acl.AceCount) {
			var ace *windows.ACCESS_ALLOWED_ACE
			require.NoError(t, windows.GetAce(acl, i, &ace))
			ret = append(ret, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
		}
		return ret
	}

	only := []string{user.User.Sid.String()}
	require.Equal(t, only, access(path))

	other := filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(other, nil, 0600))
	require.Contains(t, access(other), "S-1-1-0", "the test needs a directory that gives access")

	// the copy from before is readable for everyone
	require.NoError(t, os.WriteFile(path+".previous", []byte("older"), 0600))
	require.Contains(t, access(path+".previous"), "S-1-1-0")
	require.NoError(t, WriteCopy(path, path+".previous", []byte("old"), 0600))
	assert.Equal(t, only, access(path+".previous"))
	require.NoError(t, WriteCopy(path, path+".previous", []byte("newer"), 0600))
	assert.Equal(t, only, access(path+".previous"))
	require.NoError(t, WriteNewCopy(path, path+".damaged", []byte("old"), 0600))
	assert.Equal(t, only, access(path+".damaged"))
	require.NoError(t, ReplaceFile(path, []byte("new"), 0600))
	assert.Equal(t, only, access(path))
}
