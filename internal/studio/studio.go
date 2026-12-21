// Package studio serves the Guide studio interface from a developer's clone.
package studio

const module = "github.com/deinspanjer/agent-credentials-broker"

type library struct {
	clone     string
	store     string
	selfCheck bool
	windows   *workWindows
	tools     *pageTools
}
