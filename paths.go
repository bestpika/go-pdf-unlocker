package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
)

type target struct {
	path      string
	recursive bool
}

func parseTarget(root, name string) (target, error) {
	path, recursive := strings.CutSuffix(name, "*")
	if name == "" || strings.ContainsAny(path, "*\x00\r\n") {
		return target{}, errors.New("請指定 PDF 或目錄，僅可在目錄末尾加上一個 *")
	}
	if !filepath.IsAbs(path) {
		if filepath.VolumeName(path) != "" || strings.HasPrefix(filepath.ToSlash(path), "/") {
			return target{}, errors.New("請使用完整的絕對路徑或相對路徑")
		}
		path = filepath.Join(root, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return target{}, err
	}
	return target{abs, recursive}, nil
}

func fileKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func displayName(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}

func scan(scope target, defaults bool, rows []*entry) ([]string, error) {
	scopes := []target{scope}
	if defaults {
		scopes = append(scopes, target{filepath.Join(scope.path, "files"), true})
		for _, row := range rows {
			scopes = append(scopes, row.target)
		}
	}

	var files []string
	seen := make(map[string]bool)
	for i, s := range scopes {
		if seen[fileKey(s.path)] {
			continue
		}
		err := filepath.WalkDir(s.path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if i > 0 && path == s.path && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			key := fileKey(path)
			if d.IsDir() {
				if seen[key] || (!s.recursive && path != s.path) {
					return fs.SkipDir
				}
				// 只掃過直屬檔案的目錄，後續仍可能需要遞迴掃描。
				if s.recursive {
					seen[key] = true
				}
				return nil
			}
			if path == s.path && s.recursive && d.Type().IsRegular() {
				if defaults && i == 1 {
					return nil // 預設的 files 只在它是目錄時掃描。
				}
				return fmt.Errorf("%s 不是目錄，無法使用 *", path)
			}
			lower := strings.ToLower(d.Name())
			if !seen[key] && d.Type().IsRegular() && strings.HasSuffix(lower, ".pdf") && !strings.HasSuffix(lower, "-unlocked.pdf") {
				seen[key] = true
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
