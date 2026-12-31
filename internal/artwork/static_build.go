//go:build !cgo && !nodynamic && (linux || freebsd || netbsd)

package artwork

// Static builds need -tags nodynamic. Without it the WebP encoder links purego's
// stand-in for cgo, and the binary then needs the system C library, which the release
// image (FROM scratch) does not have. The name below is left undefined on purpose, so such
// a build stops here instead of shipping a binary that will not start.
var _ = staticBuildsNeedTagNodynamic
