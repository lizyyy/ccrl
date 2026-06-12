package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/ponzu-cms/ponzu/cmd/ponzu/addons"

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

// use `go get` to download addon and add to $GOPATH/src, useful
// for IDE auto-import and code completion, then copy entire directory
// tree to project's ./addons folder
func getAddon(addonPath string) error {

	var cmdOptions []string

	// Go get
	cmdOptions = append(cmdOptions, "get", addonPath)
	err := execAndWait(gocmd, cmdOptions...)
	if err != nil {
		return addError(err)
	}

	// copy to ./addons folder
	// resolve GOPATH
	gopath, err := getGOPATH()
	if err != nil {
		return addError(err)
	}

	pwd, err := os.Getwd()
	if err != nil {
		return addError(err)
	}

	src := filepath.Join(gopath, "src", addonPath)

	// Dir strips the addon's own name from the import path so that Replicate,
	// which re-appends the final element of src, lands the files at
	// ./addons/<full import path>.
	dest := addons.Dir(pwd, addonPath)

	err = addons.Replicate(src, dest)
	if err != nil {
		return addError(err)
	}
	return nil
}

// generic error return
func addError(err error) error {
	return errors.New("Ponzu add failed. " + "\n" + err.Error())
}

func init() {
	RegisterCmdlineCommand(addCmd)
}
