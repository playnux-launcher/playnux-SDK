package main

import (
	"flag"
	"fmt"
	"os"
)

const sdkDirName = ".playnux-sdk"

type sdkConfig struct {
	Version             string `json:"version"`
	CoreAPIVersion      int    `json:"coreApiVersion"`
	CoreAPIMinorVersion int    `json:"coreApiMinorVersion"`
	GoVersion           string `json:"goVersion"`
	CoreRef             string `json:"coreRef"`
}

type projectConfig struct {
	SDKRef  string `json:"sdkRef"`
	CoreRef string `json:"coreRef"`
}

func projectFlags(name string) (*flag.FlagSet, *string, *string) {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	project := set.String("project", ".", "path to the developer's own repository")
	core := set.String("core", "", "path to Playnux/core (defaults to ../Playnux/core)")
	return set, project, core
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "start":
		err = start(os.Args[2:])
	case "check":
		err = check(os.Args[2:])
	case "test":
		err = test(os.Args[2:])
	case "update":
		err = update(os.Args[2:])
	case "release":
		err = release(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	case "verify-release":
		err = verifyRelease(os.Args[2:])
	case "catalog":
		err = catalog(os.Args[2:])
	case "keygen":
		err = keygen(os.Args[2:])
	case "refresh-contract":
		err = refreshContract(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "playnux-sdk:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("Playnux SDK developer tool")
	fmt.Println("Usage: playnux-sdk {start|check|test|update|release|verify|verify-release|catalog|keygen|refresh-contract} [flags]")
	fmt.Println("Commands are normally run through the SDK Makefile.")
}
