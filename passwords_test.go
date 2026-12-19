package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestPasswordFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, "待處理")
	put(t, root, "a.pdf", makePDF(t, " 00123 "))
	put(t, dir, "共用.txt", []byte(" 00123 \r\n"))
	var log bytes.Buffer
	if cli([]string{"-path", root, "-pswd", "共用.txt"}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "a-unlocked.pdf")
	absent(t, root, "passwords.tsv")

	put(t, root, "子目錄/b.pdf", makePDF(t, "newgroup"))
	put(t, dir, "分組.tsv", []byte("filename\tpassword\na.pdf\tnewgroup\n"))
	if cli([]string{"-password", filepath.Join(dir, "分組.tsv"), "-path", root}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "子目錄/b-unlocked.pdf")
	absent(t, root, "passwords.tsv")
	if string(get(t, dir, "分組.tsv")) != "filename\tpassword\r\na.pdf\tnewgroup\r\n子目錄/b.pdf\t\r\n" {
		t.Fatal("應補列到指定的密碼表")
	}
	put(t, dir, "空白.txt", nil)
	put(t, dir, "多行", []byte("line1\nline2"))
	for _, invalid := range []string{"空白.txt", "多行", "不存在.tsv", "./找不到", root} {
		if cli([]string{"-path", root, "-pswd", invalid}, &log) != 2 {
			t.Fatalf("應拒絕無效密碼檔：%s", invalid)
		}
	}
	if strings.Contains(log.String(), "00123") || strings.Contains(log.String(), "newgroup") {
		t.Fatal("不得顯示檔案內的密碼")
	}
}

func TestInvalidTable(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.pdf", makePDF(t, "secret"))
	for _, bad := range []string{"a.pdf\tsecret", "b.pdf", "b.pdf\tsecret\tx", "\tsecret", "../b.pdf\tsecret", "/b.pdf\tsecret", "b.pdf\t\"secret"} {
		table := "filename\tpassword\na.pdf\tsecret\n" + bad + "\n"
		put(t, root, "passwords.tsv", []byte(table))
		log := batch(t, root, true, 2)
		if !strings.Contains(log, "第 3 行") || strings.Contains(log, "secret") || string(get(t, root, "passwords.tsv")) != table {
			t.Fatal("應回報正確行號，保留原表且不顯示密碼")
		}
		absent(t, root, "a-unlocked.pdf")
	}
}

func TestPreservePassword(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "passwords.tsv")
	put(t, root, "passwords.tsv", []byte("filename\tpassword\r\na.pdf\t\" 001\txyz \"\r\n"))
	if _, _, err := syncPasswords(path, []string{"b.pdf"}); err != nil {
		t.Fatal(err)
	}
	rows, added, err := syncPasswords(path, []string{"a.pdf", "b.pdf"})
	if err != nil || added != 0 || len(rows) != 2 || rows[0].password != " 001\txyz " || rows[1].password != "" {
		t.Fatal("應保留密碼內容與空白列", err)
	}
}
