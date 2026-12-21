package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const version = "2026.355.2"

func main() {
	os.Exit(cli(os.Args[1:], os.Stdout))
}

func cli(args []string, out io.Writer) int {
	fmt.Fprintln(out, "Go PDF Unlocker", version)
	flags := flag.NewFlagSet("go-pdf-unlocker", flag.ContinueOnError)
	flags.SetOutput(out)
	var path, password string
	flags.Func("path", "指定 PDF 或目錄，目錄末尾加 * 可包含子目錄；省略時處理執行檔同層、files 子目錄及密碼表指定位置", func(value string) error {
		if value == "" {
			return errors.New("路徑不可為空")
		}
		path = value
		return nil
	})
	var passwordCount int
	setPassword := func(value string) error {
		passwordCount++
		password = value
		return nil
	}
	flags.Func("pswd", "指定開啟密碼、文字密碼檔或 TSV 密碼表路徑", setPassword)
	flags.Func("password", "同 -pswd", setPassword)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || passwordCount > 1 || (passwordCount == 1 && password == "") {
		fmt.Fprintln(out, "請檢查參數，-pswd 或 -password 只能指定一次，密碼不可為空。")
		flags.Usage()
		return 2
	}
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			fmt.Fprintln(out, "無法定位執行檔：", err)
			return 2
		}
		return run(target{path: filepath.Dir(exe)}, true, password, out)
	}
	scope, err := parseTarget("", path)
	if err != nil {
		fmt.Fprintln(out, "路徑參數錯誤：", err)
		return 2
	}
	return run(scope, false, password, out)
}

func run(scope target, defaults bool, value string, out io.Writer) int {
	root := scope.path
	info, err := os.Lstat(root)
	if err != nil {
		fmt.Fprintln(out, "無法存取指定路徑：", err)
		return 2
	}
	switch {
	case !info.IsDir():
		if scope.recursive || !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(root), ".pdf") {
			fmt.Fprintln(out, "請指定 PDF 或目錄，只有目錄可以加上 *。")
			return 2
		}
		fmt.Fprintln(out, "指定 PDF：", root)
		root = filepath.Dir(root)
	case defaults:
		fmt.Fprintln(out, "掃描執行檔同層、files 子目錄及密碼表指定位置：", root)
	case scope.recursive:
		fmt.Fprintln(out, "遞迴掃描目錄：", root)
	default:
		fmt.Fprintln(out, "掃描目錄直屬檔案：", root)
	}
	passwords, table, err := passwordSource(root, value)
	if err != nil {
		fmt.Fprintln(out, "密碼參數錯誤：", err)
		return 2
	}
	index := make(rules)
	var rows []*entry
	if table != "" {
		rows, err = readPasswords(table, root, index)
		if err != nil {
			fmt.Fprintf(out, "無法處理 %s：%v\n", table, err)
			return 2
		}
	}
	files, err := scan(scope, defaults, rows)
	if err != nil {
		fmt.Fprintln(out, "無法掃描路徑：", err)
		return 2
	}
	if table == "" {
		rows = []*entry{{matched: true}}
	}

	var plain, existing, failed, missing, success int
	original := len(rows)
	for _, src := range files {
		name := displayName(root, src)
		var row *entry
		if table == "" {
			row = rows[0]
		} else {
			if invalid := index[target{fileKey(src), true}]; invalid != nil {
				fmt.Fprintf(out, "無法處理 %s：%s 指向 PDF，只有目錄可以加上 *。\n", table, invalid.name)
				return 2
			}
			row = index.match(src)
		}
		if _, err := os.Lstat(outputName(src)); err == nil {
			existing++
			fmt.Fprintf(out, "[略過] %s：解鎖檔案已存在\n", name)
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			failed++
			fmt.Fprintf(out, "[失敗] %s：無法檢查輸出檔案：%v\n", name, err)
			continue
		}
		encrypted, err := isEncrypted(src)
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(out, "[失敗] %s：%v\n", name, err)
		case !encrypted:
			plain++
			fmt.Fprintf(out, "[略過] %s：未加密\n", name)
		default:
			if row == nil {
				row = &entry{name: name, matched: true}
				rows = append(rows, row)
			}
			row.files = append(row.files, src)
		}
	}
	added := len(rows) - original
	if added > 0 {
		if err := writePasswords(table, rows); err != nil {
			fmt.Fprintf(out, "無法處理 %s：%v\n", table, err)
			return 2
		}
		for _, row := range rows[original:] {
			fmt.Fprintf(out, "[新增] %s：已加入 %s\n", row.name, filepath.Base(table))
		}
	}

	var password string
	for _, row := range rows {
		// 即使檔案不在待處理清單，該列仍可開始新的密碼群組。
		if row.password != "" {
			password = row.password
		}
		if !row.matched {
			fmt.Fprintf(out, "[略過] %s：掃描範圍內找不到符合的 PDF\n", row.name)
		}
		for _, src := range row.files {
			name := displayName(root, src)
			candidates := passwords
			if table != "" {
				if password == "" {
					candidates = nil
				} else {
					candidates = []string{password}
				}
			}
			if len(candidates) == 0 {
				missing++
				fmt.Fprintf(out, "[略過] %s：尚未填寫密碼\n", name)
				continue
			}
			var err error
			for _, candidate := range candidates {
				err = unlock(src, candidate)
				if err == nil || !errors.Is(err, errWrongPassword) {
					break
				}
			}
			if err != nil {
				failed++
				fmt.Fprintf(out, "[失敗] %s：%v\n", name, err)
				continue
			}
			success++
			fmt.Fprintf(out, "[成功] %s\n", name)
		}
	}
	if len(files) == 0 {
		fmt.Fprintln(out, "找不到 PDF 檔案。")
	}
	if missing > 0 {
		fmt.Fprintf(out, "請在 %s 填寫密碼後再次執行。\n", table)
	}
	fmt.Fprintf(out, "\n執行結果\n掃描檔案：%d\n未加密：%d\n已有輸出：%d\n新增紀錄：%d\n解鎖成功：%d\n解鎖失敗：%d\n缺少密碼：%d\n",
		len(files), plain, existing, added, success, failed, missing)
	if failed > 0 {
		return 1
	}
	return 0
}
