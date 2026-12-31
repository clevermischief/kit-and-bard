package reviewvideo

import "os"

// Keep provider settings and credentials out of the child process. Chrome still needs
// the OS, locale, graphics and sandbox paths for this installation.
func browserEnvironment() []string {
	var env []string
	for _, name := range []string{
		"PATH", "SystemRoot", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)", "ProgramData",
		"TEMP", "TMP", "TMPDIR", "HOME", "LANG", "LC_ALL", "DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR",
		"LD_LIBRARY_PATH", "LIBVA_DRIVER_NAME", "LIBVA_DRIVERS_PATH", "CHROME_DEVEL_SANDBOX",
	} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}
