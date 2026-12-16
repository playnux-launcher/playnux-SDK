package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func addIgnoreEntries(file string, entries []string) error {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		data = nil
	} else if err != nil {
		return err
	}
	text := string(data)
	missing := []string{}
	for _, item := range entries {
		if !containsLine(text, item) {
			missing = append(missing, item)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	var b strings.Builder
	if text != "" && !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	if !strings.Contains(text, "# Playnux SDK local development files") {
		b.WriteString("\n# Playnux SDK local development files\n")
	}
	for _, item := range missing {
		b.WriteString(item)
		b.WriteByte('\n')
	}
	return os.WriteFile(file, append(data, []byte(b.String())...), 0o644)
}

func containsLine(text, line string) bool {
	for _, existing := range strings.Split(text, "\n") {
		if strings.TrimSpace(existing) == line {
			return true
		}
	}
	return false
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) || rel == sdkDirName || strings.HasPrefix(rel, sdkDirName+string(filepath.Separator)) || rel == "make-start" || rel == "dist" || rel == ".cache" || rel == "node_modules" {
			return filepath.SkipDir
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		to := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		mode := fs.FileMode(0o644)
		if info, err := entry.Info(); err == nil && info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		return copyFile(path, to, mode)
	})
}

func replaceTreeContents(src, dst string) error {
	entries, err := os.ReadDir(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	return copyTree(src, dst)
}

func copyFile(src, dst string, mode fs.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode)
}

func samePath(a, b string) bool {
	x, err1 := filepath.Abs(a)
	y, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && filepath.Clean(x) == filepath.Clean(y)
}

func containsPath(paths []string, candidate string) bool {
	for _, path := range paths {
		if samePath(path, candidate) {
			return true
		}
	}
	return false
}
