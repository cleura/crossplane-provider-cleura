package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/crossplane/upjet/v2/pkg/pipeline"

	"github.com/cleura/crossplane-provider-cleura/config"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] == "" {
		panic("root directory is required to be given as argument")
	}
	rootDir := os.Args[1]
	absRootDir, err := filepath.Abs(rootDir)
	if err != nil {
		panic(fmt.Sprintf("cannot calculate the absolute path with %s", rootDir))
	}
	pc := config.GetProvider()
	pipeline.Run(pc, config.GetProviderNamespaced(), absRootDir)
	if err := writeGeneratedList(pc.Resources, filepath.Join(absRootDir, "config", "generated.lst")); err != nil {
		panic(err)
	}
}

// writeGeneratedList records the Terraform resources that were generated, as
// a JSON array. make schema-version-diff reads it to report resources whose
// Terraform state schema version changed with a provider update.
func writeGeneratedList[T any](resources map[string]T, path string) error {
	names := make([]string, 0, len(resources))
	for name := range resources {
		names = append(names, name)
	}
	sort.Strings(names)
	b, err := json.Marshal(names)
	if err != nil {
		return fmt.Errorf("cannot marshal the list of generated resources: %w", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("cannot write the list of generated resources: %w", err)
	}
	return nil
}
