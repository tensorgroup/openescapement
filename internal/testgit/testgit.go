// Package testgit is for tests only: no product code imports it.
//
// Git 2.54 starts detached auto maintenance after a commit or a tag. That
// process writes into .git while t.TempDir removes the repository, and the
// cleanup then fails with "directory not empty". Main turns auto
// maintenance and auto gc off for every git process a test starts, through
// GIT_CONFIG_COUNT. Product code keeps git's defaults.
package testgit

import (
	"os"
	"strconv"
	"testing"
)

// settings are the git config values every test git process gets.
var settings = [][2]string{
	{"maintenance.auto", "false"},
	{"gc.auto", "0"},
}

// Quiet adds settings to the GIT_CONFIG_COUNT entries of the process
// environment. Entries that are already set are kept: the new ones go after
// them.
func Quiet() error {
	n := 0
	if v := os.Getenv("GIT_CONFIG_COUNT"); v != "" {
		var err error
		if n, err = strconv.Atoi(v); err != nil {
			return err
		}
	}
	for _, kv := range settings {
		i := strconv.Itoa(n)
		if err := os.Setenv("GIT_CONFIG_KEY_"+i, kv[0]); err != nil {
			return err
		}
		if err := os.Setenv("GIT_CONFIG_VALUE_"+i, kv[1]); err != nil {
			return err
		}
		n++
	}
	return os.Setenv("GIT_CONFIG_COUNT", strconv.Itoa(n))
}

// Main runs Quiet, then the tests. Call it from a package's TestMain.
func Main(m *testing.M) {
	if err := Quiet(); err != nil {
		panic("testgit: " + err.Error())
	}
	os.Exit(m.Run())
}
