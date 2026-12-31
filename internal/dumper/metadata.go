package dumper

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const dumpMetadataName = "metadata"
const dumpMetadataVersion = 1

var errDumpInventoryMismatch = errors.New("dump inventory mismatch")

type dumpMetadata struct {
	Version  int              `json:"version"`
	Complete bool             `json:"complete"`
	Files    map[string]int64 `json:"files"`
}

func writeDumpMetadata(dir string, metadata dumpMetadata) error {
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	tempDir, err := os.MkdirTemp(dir, ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(tempDir)

	path := filepath.Join(tempDir, dumpMetadataName)
	defer os.Remove(path)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}

	// Readers see either the incomplete marker or the entire finished inventory.
	return os.Rename(path, filepath.Join(dir, dumpMetadataName))
}

func finishDump(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	files := make(map[string]int64)
	for _, entry := range entries {
		if entry.Name() == dumpMetadataName {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected entry in dump directory: %q", entry.Name())
		}
		files[entry.Name()] = info.Size()
	}
	return writeDumpMetadata(dir, dumpMetadata{
		Version: dumpMetadataVersion, Complete: true, Files: files,
	})
}

// readDumpInventory returns nil for legacy folders, which have no metadata or
// an empty metadata file. A verified inventory can be empty.
func readDumpInventory(dir string) (map[string]struct{}, error) {
	data, err := os.ReadFile(filepath.Join(dir, dumpMetadataName))
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(data) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read dump metadata: %w", err)
	}

	var metadata dumpMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, fmt.Errorf("invalid dump metadata: %w", err)
	}
	if metadata.Version != dumpMetadataVersion {
		return nil, fmt.Errorf("unsupported dump metadata version %d", metadata.Version)
	}
	if !metadata.Complete || metadata.Files == nil {
		return nil, errors.New("incomplete dump: export did not finish; create a new dump before restoring")
	}

	paths := make(map[string]struct{}, len(metadata.Files))
	for _, name := range slices.Sorted(maps.Keys(metadata.Files)) {
		if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." || name == dumpMetadataName {
			return nil, fmt.Errorf("invalid file name in dump metadata: %q", name)
		}
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("incomplete dump: cannot read %q: %w", name, err)
		}
		if !info.Mode().IsRegular() || info.Size() != metadata.Files[name] {
			return nil, fmt.Errorf("incomplete dump: %q does not match the dump metadata", name)
		}
		paths[path] = struct{}{}
	}
	return paths, nil
}
