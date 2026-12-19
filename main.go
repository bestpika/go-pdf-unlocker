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

const version = "2026.353.1"

func main() {
	os.Exit(cli(os.Args[1:], os.Stdout))
}

func cli(args []string, out io.Writer) int {
	fmt.Fprintln(out, "Go PDF Unlocker", version)
	flags := flag.NewFlagSet("go-pdf-unlocker", flag.ContinueOnError)
	flags.SetOutput(out)
	var path, password string
	flags.Func("path", "指定要遞迴掃描的目錄，省略時處理執行檔同層及 files 子目錄", func(value string) error {
		if value == "" {
			return errors.New("目錄不可為空")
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
	flags.Func("pswd", "指定開啟密碼、單行密碼檔或 TSV 密碼表路徑", setPassword)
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
	var root string
	var err error
	if path == "" {
		root, err = os.Executable()
		root = filepath.Dir(root)
	} else {
		root, err = filepath.Abs(path)
	}
	if err != nil {
		fmt.Fprintln(out, "無法定位目錄：", err)
		return 2
	}
	return run(root, path != "", password, out)
}

func run(root string, recursive bool, value string, out io.Writer) int {
	password, table, err := passwordSource(root, value)
	if err != nil {
		fmt.Fprintln(out, "密碼參數錯誤：", err)
		return 2
	}
	if recursive {
		fmt.Fprintln(out, "遞迴掃描目錄：", root)
	} else {
		fmt.Fprintln(out, "掃描執行檔同層及 files 子目錄：", root)
	}

	var plain, existing, failed, missing, success int
	var pending []string
	// 保留已略過的檔名，讀表時才能區分已略過與已移除的檔案。
	scanned := make(map[string]string)
	err = fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." && !d.IsDir() {
			return errors.New("指定路徑不是目錄")
		}
		if d.IsDir() {
			if !recursive && name != "." && !strings.Contains(name, "/") && fileKey(name) != "files" {
				return fs.SkipDir
			}
			return nil
		}
		lower := strings.ToLower(name)
		if !d.Type().IsRegular() || !strings.HasSuffix(lower, ".pdf") || strings.HasSuffix(lower, "-unlocked.pdf") {
			return nil
		}
		key := fileKey(name)
		scanned[key] = ""
		src := filepath.Join(root, name)
		if _, err := os.Lstat(outputName(src)); err == nil {
			existing++
			fmt.Fprintf(out, "[略過] %s：解鎖檔案已存在\n", name)
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			failed++
			fmt.Fprintf(out, "[失敗] %s：無法檢查輸出檔案：%v\n", name, err)
			return nil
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
			pending = append(pending, name)
			scanned[key] = src
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(out, "無法掃描目錄：", err)
		return 2
	}

	var rows []entry
	var added int
	if password != "" {
		for _, name := range pending {
			rows = append(rows, entry{name: name})
		}
	} else {
		rows, added, err = syncPasswords(table, pending)
		if err != nil {
			fmt.Fprintf(out, "無法處理 %s：%v\n", table, err)
			return 2
		}
		for _, row := range rows[len(rows)-added:] {
			fmt.Fprintf(out, "[新增] %s：已加入 %s\n", row.name, filepath.Base(table))
		}
	}

	for _, row := range rows {
		// 即使檔案不在待處理清單，該列仍可開始新的密碼群組。
		if row.password != "" {
			password = row.password
		}
		src, found := scanned[fileKey(row.name)]
		switch {
		case !found:
			fmt.Fprintf(out, "[略過] %s：掃描範圍內找不到檔案\n", row.name)
		case src == "":
			continue
		case password == "":
			missing++
			fmt.Fprintf(out, "[略過] %s：尚未填寫密碼\n", row.name)
		default:
			if err := unlock(src, password); err != nil {
				failed++
				fmt.Fprintf(out, "[失敗] %s：%v\n", row.name, err)
				continue
			}
			success++
			fmt.Fprintf(out, "[成功] %s\n", row.name)
		}
	}
	if len(scanned) == 0 {
		fmt.Fprintln(out, "找不到 PDF 檔案。")
	}
	if missing > 0 {
		fmt.Fprintf(out, "請在 %s 填寫密碼後再次執行。\n", table)
	}
	fmt.Fprintf(out, "\n執行結果\n掃描檔案：%d\n未加密：%d\n已有輸出：%d\n新增紀錄：%d\n解鎖成功：%d\n解鎖失敗：%d\n缺少密碼：%d\n",
		len(scanned), plain, existing, added, success, failed, missing)
	if failed > 0 {
		return 1
	}
	return 0
}
