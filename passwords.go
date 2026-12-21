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
	"strings"
	"unicode/utf8"
)

type entry struct {
	target
	name     string
	password string
	matched  bool
	files    []string
}

const maxPasswords = 10

func passwordSource(root, value string) (passwords []string, table string, err error) {
	if value == "" {
		table = filepath.Join(root, "passwords.tsv")
		if _, err := os.Stat(table); !errors.Is(err, fs.ErrNotExist) {
			return nil, table, err
		}
		value = filepath.Join(root, "password.txt")
	}
	ext := strings.ToLower(filepath.Ext(value))
	info, err := os.Stat(value)
	if err != nil {
		if table != "" && errors.Is(err, fs.ErrNotExist) {
			return nil, table, nil
		}
		path := filepath.ToSlash(value)
		if filepath.IsAbs(value) || strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") ||
			ext == ".tsv" || ext == ".txt" || errors.Is(err, fs.ErrPermission) {
			return nil, "", errors.New("找不到密碼檔或無法存取，請確認路徑及讀取權限")
		}
		return []string{value}, "", nil
	}
	if !info.Mode().IsRegular() {
		return nil, "", errors.New("密碼檔必須是一般檔案")
	}
	if ext == ".tsv" {
		return nil, value, nil
	}
	f, err := os.Open(value)
	if err != nil {
		return nil, "", errors.New("無法開啟密碼檔，請確認讀取權限")
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	first := true
	for len(passwords) < maxPasswords && lines.Scan() {
		line := lines.Text()
		if first {
			line = strings.TrimPrefix(line, "\uFEFF")
			first = false
		}
		if line == "" {
			continue
		}
		if !utf8.ValidString(line) || strings.ContainsAny(line, "\x00\r") {
			return nil, "", errors.New("密碼檔必須是 UTF-8 文字，每行一組密碼")
		}
		passwords = append(passwords, line)
	}
	if len(passwords) < maxPasswords && lines.Err() != nil {
		return nil, "", errors.New("無法讀取密碼檔，請確認檔案內容")
	}
	if len(passwords) == 0 {
		return nil, "", errors.New("密碼檔必須包含至少一組非空的 UTF-8 密碼")
	}
	return passwords, "", nil
}

type rules map[target]*entry

func (r rules) match(path string) *entry {
	// 依優先順序比對，較廣的規則也要標記，避免誤報找不到檔案。
	var best *entry
	check := func(key target) {
		if row := r[key]; row != nil {
			row.matched = true
			if best == nil {
				best = row
			}
		}
	}
	path = fileKey(path)
	check(target{path, false})
	dir := filepath.Dir(path)
	check(target{dir, false})
	for {
		check(target{dir, true})
		parent := filepath.Dir(dir)
		if dir == parent {
			return best
		}
		dir = parent
	}
}

func writePasswords(path string, rows []*entry) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".passwords-*.tmp")
	if err != nil {
		return err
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
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func readPasswords(path, root string, index rules) ([]*entry, error) {
	in, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer in.Close()
	r := csv.NewReader(in)
	r.Comma = '\t'
	r.FieldsPerRecord = 2
	header, err := r.Read()
	if err != nil || header[0] != "filename" || header[1] != "password" {
		return nil, errors.New("第 1 行應為 filename 和 password，請用 Tab 分隔")
	}
	var rows []*entry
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
		scope, err := parseTarget(root, name)
		if err != nil {
			return nil, fmt.Errorf("第 %d 行：%w", line, err)
		}
		key := target{fileKey(scope.path), scope.recursive}
		if index[key] != nil {
			return nil, fmt.Errorf("第 %d 行路徑規則重複", line)
		}
		row := &entry{target: scope, name: name, password: fields[1]}
		index[key] = row
		rows = append(rows, row)
	}
}
