package config

import "path/filepath"

// ToolDirs are where the broker looks for a tool that tools does not set.
var ToolDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// ResolveTool returns the path of a tool, or "" when it is not found. A path
// set in tools is the only one tried; otherwise the first of dirs that holds
// a regular file named name. The broker never searches PATH for a tool.
func ResolveTool(name string, tools map[string]string, dirs []string, isFile func(string) bool) string {
	if path, configured := tools[name]; configured {
		if filepath.IsAbs(path) && isFile(path) {
			return path
		}
		return ""
	}
	for _, dir := range dirs {
		if path := filepath.Join(dir, name); isFile(path) {
			return path
		}
	}
	return ""
}
