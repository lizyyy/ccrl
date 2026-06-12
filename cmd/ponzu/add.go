package main

import (
	"errors"
	"os"

	"github.com/ponzu-cms/ponzu/cmd/ponzu/addon"
	"github.com/spf13/cobra"
)

var addCmd = &cobra.Command{
	Use:     "add <import path>",
	Aliases: []string{"a"},
	Short:   "Downloads addon from specified import path",
	Long: `Downloads addon from specified import path to $GOPATH/src and copys it to the
current project's addons directory. Must be called from within a Ponzu project directory. Addon
needs to imported in at least one content item for it to be included in the Ponzu server build.`,
	Example: `$ ponzu add github.com/bosssauce/fbscheduler`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// expecting two args, add/a and the go gettable package uri
		if len(args) < 1 {
			return errors.New("no import path provided")
		}

		return getAddon(args[0])
	},
}

// getAddon uses `go get` to download addon and add to $GOPATH/src, useful
// for IDE auto-import and code completion, then copies the entire directory
// tree to project's ./addons folder.
func getAddon(addonPath string) error {
	cmdOptions := []string{"get", addonPath}
	if err := execAndWait(gocmd, cmdOptions...); err != nil {
		return err
	}

	gopath, err := getGOPATH()
	if err != nil {
		return err
	}

	pwd, err := os.Getwd()
	if err != nil {
		return err
	}

	return addon.Install(gopath, addonPath, pwd)
}

func init() {
	RegisterCmdlineCommand(addCmd)
}
