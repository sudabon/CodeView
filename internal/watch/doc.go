// Package watch provides OS-specific filesystem watching (FSEvents on macOS,
// fsnotify on Linux, and polling fallback) along with event debouncing and
// SPEC §13.2 path classification.
package watch
