package main

import (
	"bytes"
	"fmt"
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
	if cli([]string{"-password", filepath.Join(dir, "分組.tsv"), "-path", filepath.Join(root, "*")}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "子目錄/b-unlocked.pdf")
	absent(t, root, "passwords.tsv")
	if string(get(t, dir, "分組.tsv")) != "filename\tpassword\r\na.pdf\tnewgroup\r\n子目錄/b.pdf\t\r\n" {
		t.Fatal("應補列到指定的密碼表")
	}
	put(t, dir, "空白.txt", nil)
	put(t, dir, "無效", []byte{0xff, 0xfe})
	put(t, dir, "含NUL", []byte("a\x00b"))
	for _, invalid := range []string{"空白.txt", "無效", "含NUL", "不存在.tsv", "./找不到", root} {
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
	for _, bad := range []string{"a.pdf\tsecret", "b.pdf", "b.pdf\tsecret\tx", "\tsecret", "a/**\tsecret", "*.pdf\tsecret", filepath.Join(root, "a.pdf") + "\tsecret", "b.pdf\t\"secret"} {
		table := "filename\tpassword\na.pdf\tsecret\n" + bad + "\n"
		put(t, root, "passwords.tsv", []byte(table))
		log := batch(t, root, true, 2)
		if !strings.Contains(log, "第 3 行") || strings.Contains(log, "secret") || string(get(t, root, "passwords.tsv")) != table {
			t.Fatal("應回報正確行號，保留原表且不顯示密碼")
		}
		absent(t, root, "a-unlocked.pdf")
	}
	put(t, root, "passwords.tsv", []byte("filename\tpassword\na.pdf*\tsecret\n"))
	batch(t, root, true, 2)
	absent(t, root, "a-unlocked.pdf")
}

func TestPreservePassword(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "passwords.tsv")
	put(t, root, "passwords.tsv", []byte("filename\tpassword\r\na.pdf\t\" 001\txyz \"\r\n"))
	rows, err := readPasswords(path, root, make(rules))
	if err != nil {
		t.Fatal(err)
	}
	if err := writePasswords(path, append(rows, &entry{name: "b.pdf"})); err != nil {
		t.Fatal(err)
	}
	if string(get(t, root, "passwords.tsv")) != "filename\tpassword\r\na.pdf\t\" 001\txyz \"\r\nb.pdf\t\r\n" {
		t.Fatal("應保留密碼內容與空白列")
	}
}

func TestDefaultPasswordFile(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.pdf", makePDF(t, " 0123 "))
	put(t, root, "b.pdf", makePDF(t, "table-pass"))
	put(t, root, "password.txt", []byte(" 0123 \r\n"))
	var log bytes.Buffer
	if cli([]string{"-path", filepath.Join(root, "a.pdf")}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "a-unlocked.pdf")
	absent(t, root, "b-unlocked.pdf")
	absent(t, root, "passwords.tsv")

	put(t, root, "c.pdf", makePDF(t, "second"))
	put(t, root, "password.txt", []byte("wrong\n\n表單密碼\ntable-pass\nsecond\n"))
	if cli([]string{"-path", root}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "b-unlocked.pdf")
	get(t, root, "c-unlocked.pdf")
	absent(t, root, "passwords.tsv")

	put(t, root, "d.pdf", makePDF(t, "table-pass"))
	put(t, root, "passwords.tsv", []byte("filename\tpassword\nd.pdf\ttable-pass\n"))
	put(t, root, "password.txt", []byte("wrong\n"))
	batch(t, root, false, 0)
	get(t, root, "d-unlocked.pdf")
}

func TestPasswordLimit(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.pdf", makePDF(t, "第11組"))
	lines := make([]string, 0, 11)
	for i := 0; i < 10; i++ {
		lines = append(lines, fmt.Sprintf("錯誤%d", i))
	}
	lines = append(lines, "第11組")
	put(t, root, "password.txt", []byte(strings.Join(lines, "\n")))
	log := batch(t, root, false, 1)
	if !strings.Contains(log, "解鎖失敗：1") || strings.Contains(log, "第11組") {
		t.Fatal(log)
	}
	absent(t, root, "a-unlocked.pdf")
}

func TestPasswordFileArgument(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "pdfs")
	put(t, root, "a.pdf", makePDF(t, "第二組"))
	put(t, dir, "多組.txt", []byte("第一組\n第二組\n"))
	var log bytes.Buffer
	if cli([]string{"-path", root, "-pswd", filepath.Join(dir, "多組.txt")}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "a-unlocked.pdf")
	absent(t, root, "passwords.tsv")
}

func TestPathScope(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	root := filepath.Join(dir, "帳單")
	locked := makePDF(t, "same")
	put(t, root, "a.pdf", locked)
	put(t, root, "子目錄/b.pdf", locked)
	put(t, dir, "其他/c.pdf", locked)
	table := "filename\tpassword\n*\tsame\n../其他/*\t\n"
	put(t, root, "passwords.tsv", []byte(table))
	var log bytes.Buffer
	if cli([]string{"-path", "帳單"}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "a-unlocked.pdf")
	absent(t, root, "子目錄/b-unlocked.pdf")
	absent(t, dir, "其他/c-unlocked.pdf")
	if cli([]string{"-path", "帳單*"}, &log) != 0 {
		t.Fatal(log.String())
	}
	get(t, root, "子目錄/b-unlocked.pdf")
	absent(t, dir, "其他/c-unlocked.pdf")
	batch(t, root, false, 0)
	get(t, dir, "其他/c-unlocked.pdf")
	if string(get(t, root, "passwords.tsv")) != table {
		t.Fatal("目錄規則涵蓋的檔案不應補列")
	}
}

func TestDirectoryRules(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	put(t, root, "files/甲/指定.pdf", makePDF(t, "single"))
	put(t, root, "files/甲/同層.pdf", makePDF(t, "folder"))
	put(t, root, "files/甲/子目錄/a.pdf", makePDF(t, "nested"))
	put(t, root, "files/乙/b.pdf", makePDF(t, "parent"))
	put(t, other, "c.pdf", makePDF(t, "parent"))
	put(t, other, "略過/d.pdf", makePDF(t, "parent"))
	table := "filename\tpassword\nfiles/甲/\tfolder\n" + filepath.Join(root, "files/甲/指定.pdf") +
		"\tsingle\nfiles/甲/*\tnested\nfiles/*\tparent\n" + other + "\t\n"
	put(t, root, "passwords.tsv", []byte(table))
	log := batch(t, root, false, 0)
	if !strings.Contains(log, "掃描檔案：5") || !strings.Contains(log, "解鎖成功：5") ||
		strings.Contains(log, "[略過]") || string(get(t, root, "passwords.tsv")) != table {
		t.Fatal(log)
	}
	get(t, other, "c-unlocked.pdf")
	absent(t, other, "略過/d-unlocked.pdf")
}
