package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func makePDF(t *testing.T, password string) []byte {
	t.Helper()
	var plain, encrypted bytes.Buffer
	conf := model.NewStatelessConfiguration()
	if err := api.Create(t.Context(), nil, strings.NewReader(`{"pages":{"1":{"content":{}}}}`), &plain, conf); err != nil {
		t.Fatal(err)
	}
	if password == "" {
		return plain.Bytes()
	}
	conf.UserPW, conf.OwnerPW = password, "test-owner"
	if err := api.Encrypt(t.Context(), bytes.NewReader(plain.Bytes()), &encrypted, conf); err != nil {
		t.Fatal(err)
	}
	return encrypted.Bytes()
}

func put(t *testing.T, root, name string, data []byte) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func absent(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Fatalf("不應產生 %s：%v", name, err)
	}
}

func batch(t *testing.T, root string, recursive bool, want int) string {
	t.Helper()
	var log bytes.Buffer
	if code := run(target{root, recursive}, !recursive, "", &log); code != want {
		t.Fatalf("結束代碼 %d，預期 %d：\n%s", code, want, log.String())
	}
	return log.String()
}

func TestDirectPassword(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	locked := makePDF(t, "00123abc")
	put(t, root, "a.pdf", locked)
	put(t, root, "一般.pdf", makePDF(t, ""))
	var log bytes.Buffer
	if cli([]string{"-pswd", "00123abc", "-path", "."}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "a-unlocked.pdf")
	absent(t, root, "一般-unlocked.pdf")
	absent(t, root, "passwords.tsv")

	put(t, root, "子目錄/b.pdf", locked)
	put(t, root, "passwords.tsv", []byte("格式錯誤"))
	if cli([]string{"-path", "*", "-password=00123abc"}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "子目錄/b-unlocked.pdf")
	if string(get(t, root, "passwords.tsv")) != "格式錯誤" {
		t.Fatal("直接指定密碼時不應更新 TSV")
	}
	put(t, root, "c.pdf", locked)
	put(t, root, "passwords.tsv", []byte("filename\tpassword\nc.pdf\t00123abc\n"))
	if cli([]string{"-path", root, "-password", "wrong"}, &log) != 1 {
		t.Fatal("指定密碼錯誤時不應改用 TSV")
	}
	absent(t, root, "c-unlocked.pdf")
	for _, args := range [][]string{{"-path", "a.pdf*"}, {"-path", "*.pdf"}, {"-path", "passwords.tsv"}, {"-path", ""}, {"-pswd="}, {"-pswd", "00123abc", "-password", "wrong"}} {
		if cli(args, &log) != 2 {
			t.Fatal("應拒絕無效參數")
		}
	}
	if strings.Contains(log.String(), "00123abc") || strings.Contains(log.String(), "wrong") {
		t.Fatal("不得顯示命令列密碼")
	}
}

func TestScanAndUnlock(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	put(t, root, "無鎖.PDF", makePDF(t, ""))
	put(t, root, "backup/帳單.pdf", makePDF(t, "elsewhere"))
	batch(t, root, false, 0)
	absent(t, root, "passwords.tsv")
	absent(t, root, "無鎖-unlocked.pdf")

	locked := makePDF(t, "001234")
	put(t, root, "01.PDF", locked)
	put(t, root, "files/十二 月/01.pdf", locked)
	batch(t, root, false, 0)
	const initial = "filename\tpassword\r\n01.PDF\t\r\nfiles/十二 月/01.pdf\t\r\n"
	if got := string(get(t, root, "passwords.tsv")); got != initial {
		t.Fatalf("建表內容錯誤：%q", got)
	}
	filled := strings.Replace(initial, "01.PDF\t", "01.PDF\t001234", 1)
	put(t, root, "passwords.tsv", []byte(filled))
	log := batch(t, root, false, 0)
	if strings.Contains(log, "001234") || !strings.Contains(log, "解鎖成功：2") {
		t.Fatal("密碼外洩或統計錯誤")
	}
	for _, name := range []string{"01-unlocked.pdf", "files/十二 月/01-unlocked.pdf"} {
		doc, err := api.ReadAndValidate(t.Context(), bytes.NewReader(get(t, root, name)), model.NewStatelessConfiguration())
		if err != nil || doc.Encrypt != nil || doc.PageCount != 1 {
			t.Fatalf("副本無法免密碼開啟：%s：%v", name, err)
		}
	}
	if !bytes.Equal(get(t, root, "01.PDF"), locked) {
		t.Fatal("原檔遭修改")
	}
	put(t, root, "01-unlocked.pdf", []byte("既有副本"))
	put(t, root, "files/02.pdf", locked)
	batch(t, root, false, 0)
	if string(get(t, root, "01-unlocked.pdf")) != "既有副本" || string(get(t, root, "passwords.tsv")) != filled+"files/02.pdf\t\r\n" {
		t.Fatal("重跑覆寫副本或補列內容錯誤")
	}
	get(t, root, "files/02-unlocked.pdf")
	absent(t, root, "01-unlocked-unlocked.pdf")
}

func TestGroupsAndFailures(t *testing.T) {
	root := t.TempDir()
	first, second := makePDF(t, "groupA"), makePDF(t, "groupB")
	put(t, root, "無密碼.pdf", first)
	put(t, root, "一般.pdf", makePDF(t, ""))
	put(t, root, "子目錄/a.pdf", first)
	put(t, root, "子目錄/b.pdf", second)
	put(t, root, "錯誤.pdf", first)
	put(t, root, "損毀.pdf", []byte("invalid"))
	table := "filename\tpassword\n無密碼.pdf\t\n一般.pdf\tgroupA\n子目錄/a.pdf\t\n已移除.pdf\tgroupB\n錯誤.pdf\t\n子目錄/b.pdf\t\n"
	put(t, root, "passwords.tsv", []byte(table))
	log := batch(t, root, true, 1)
	for _, s := range []string{"已移除.pdf", "密碼錯誤", "解鎖成功：2", "解鎖失敗：2", "缺少密碼：1"} {
		if !strings.Contains(log, s) {
			t.Fatalf("缺少 %s：\n%s", s, log)
		}
	}
	absent(t, root, "無密碼-unlocked.pdf")
	absent(t, root, "錯誤-unlocked.pdf")
	get(t, root, "子目錄/a-unlocked.pdf")
	get(t, root, "子目錄/b-unlocked.pdf")
	if string(get(t, root, "passwords.tsv")) != table {
		t.Fatal("未補列時不應改寫密碼表")
	}
}
