//go:build !windows

package install

// Off Windows there is nothing to register: these keep the package building for the Linux tests.

func (p Paths) Register(string) error            { return nil }
func RegisteredVersion() string                  { return "" }
func Unregister() error                          { return nil }
func ShortcutPath() string                       { return "" }
func MakeShortcut(string, string) error          { return nil }
func (p Paths) EnsureShortcut()                  {}
func RepointShortcuts([]string, string) []string { return nil }
func RemoveRunEntriesFor([]string) []string      { return nil }
func RemoveShortcutsTo(string)                   {}
func StartsWithWindows() bool                    { return false }
func (p Paths) SetStartWithWindows(bool) error   { return nil }
func StopOrphanTunnels() []string                { return nil }
func StopOthers()                                {}
func RemoveDirLater(string) error                { return nil }
func Ask(string) bool                            { return false }
func Tell(string)                                {}
func ExeVersion(string) string                   { return "" }
