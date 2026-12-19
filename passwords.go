package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

type entry struct {
	name     string
	password string
}

func passwordSource(root, value string) (password, table string, err error) {
	if value == "" {
		return "", filepath.Join(root, "passwords.tsv"), nil
	}
	ext := strings.ToLower(filepath.Ext(value))
	info, err := os.Stat(value)
	if err != nil {
		path := filepath.ToSlash(value)
		if filepath.IsAbs(value) || strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") ||
			ext == ".tsv" || ext == ".txt" || errors.Is(err, fs.ErrPermission) {
			return "", "", errors.New("找不到密碼檔或無法存取，請確認路徑及讀取權限")
		}
		return value, "", nil
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("密碼檔必須是一般檔案")
	}
	if ext == ".tsv" {
		return "", value, nil
	}
	f, err := os.Open(value)
	if err != nil {
		return "", "", errors.New("無法開啟密碼檔，請確認讀取權限")
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	if lines.Scan() {
		password = strings.TrimPrefix(lines.Text(), "\uFEFF")
	}
	if password == "" || !utf8.ValidString(password) || strings.ContainsAny(password, "\x00\r") || lines.Scan() || lines.Err() != nil {
		return "", "", errors.New("密碼檔必須是單行、非空的 UTF-8 文字")
	}
	return password, "", nil
}

func fileKey(name string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.ToSlash(name))
	}
	return name
}

func syncPasswords(path string, pending []string) ([]entry, int, error) {
	var rows []entry
	seen := make(map[string]bool)
	f, err := os.Open(path)
	if err == nil {
		rows, err = readPasswords(f, seen)
		f.Close()
		if err != nil {
			return nil, 0, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, err
	}

	original := len(rows)
	for _, name := range pending {
		if !seen[fileKey(name)] {
			rows = append(rows, entry{name: name})
		}
	}
	added := len(rows) - original
	if added == 0 {
		return rows, 0, nil
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".passwords-*.tmp")
	if err != nil {
		return nil, 0, err
	}
	defer os.Remove(tmp.Name())
	w := csv.NewWriter(tmp)
	w.Comma = '\t'
	w.UseCRLF = true
	w.Write([]string{"filename", "password"})
	for _, row := range rows {
		w.Write([]string{row.name, row.password})
	}
	w.Flush()
	if err := errors.Join(w.Error(), tmp.Close()); err != nil {
		return nil, 0, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, 0, err
	}
	return rows, added, nil
}

func readPasswords(in io.Reader, seen map[string]bool) ([]entry, error) {
	r := csv.NewReader(in)
	r.Comma = '\t'
	r.FieldsPerRecord = 2
	header, err := r.Read()
	if err != nil || header[0] != "filename" || header[1] != "password" {
		return nil, errors.New("第 1 行應為 filename 和 password，請用 Tab 分隔")
	}
	var rows []entry
	for {
		fields, err := r.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			var parse *csv.ParseError
			if errors.As(err, &parse) {
				return nil, fmt.Errorf("第 %d 行格式錯誤，請檢查 Tab 分隔與引號", parse.Line)
			}
			return nil, err
		}
		line, _ := r.FieldPos(0)
		name := fields[0]
		if !utf8.ValidString(name) || !utf8.ValidString(fields[1]) {
			return nil, fmt.Errorf("第 %d 行不是有效的 UTF-8", line)
		}
		if !filepath.IsLocal(name) || !fs.ValidPath(filepath.ToSlash(name)) || !strings.EqualFold(filepath.Ext(name), ".pdf") {
			return nil, fmt.Errorf("第 %d 行請使用目錄內的 PDF 相對路徑", line)
		}
		key := fileKey(name)
		if seen[key] {
			return nil, fmt.Errorf("第 %d 行檔名重複", line)
		}
		seen[key] = true
		rows = append(rows, entry{name, fields[1]})
	}
}
