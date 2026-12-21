package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func refreshContract(args []string) error {
	set := flag.NewFlagSet("refresh-contract", flag.ContinueOnError)
	coreArg := set.String("core", "../Playnux/core", "path to Playnux/core")
	if err := set.Parse(args); err != nil {
		return err
	}
	sdk, err := sdkRoot()
	if err != nil {
		return err
	}
	core, err := filepath.Abs(*coreArg)
	if err != nil {
		return err
	}
	schema, err := readCoreSchema(filepath.Join(core, "plugins", "api", "manifest.go"))
	if err != nil {
		return err
	}
	contractPath := filepath.Join(sdk, "contracts", "core.json")
	var contract map[string]any
	data, err := os.ReadFile(contractPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		return err
	}
	contract["apiVersion"] = schema.APIVersion
	contract["apiMinorVersion"] = schema.APIMinorVersion
	contract["kinds"] = schema.Kinds
	contract["surfaces"] = schema.Surfaces
	contract["capabilities"] = schema.Capabilities
	contract["entities"] = schema.Entities
	contract["valueTypes"] = schema.ValueTypes
	data, err = json.MarshalIndent(contract, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(contractPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	configPath := filepath.Join(sdk, "sdk.json")
	var config sdkConfig
	data, err = os.ReadFile(configPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return err
	}
	config.CoreAPIVersion = schema.APIVersion
	config.CoreAPIMinorVersion = schema.APIMinorVersion
	data, err = json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(configPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	updated := 0
	err = filepath.WalkDir(filepath.Join(sdk, "templates"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		if entry.IsDir() || entry.Name() != "plugin.json" {
			return nil
		}
		var manifest map[string]any
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			return err
		}
		manifest["apiVersion"] = schema.APIVersion
		manifest["apiMinorVersion"] = schema.APIMinorVersion
		data, err = json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			return err
		}
		updated++
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("Updated SDK contract snapshot to Core API %d.%d and %d example manifests. Review tests and docs before release.\n", schema.APIVersion, schema.APIMinorVersion, updated)
	return nil
}
