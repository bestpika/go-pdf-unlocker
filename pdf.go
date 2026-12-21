package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

var errWrongPassword = errors.New("密碼錯誤")

func outputName(src string) string {
	return strings.TrimSuffix(src, filepath.Ext(src)) + "-unlocked.pdf"
}

func isEncrypted(src string) (bool, error) {
	f, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer f.Close()
	doc, err := api.ReadAndValidate(context.Background(), f, model.NewStatelessConfiguration())
	switch {
	case errors.Is(err, pdfcpu.ErrWrongPassword):
		return true, nil
	case errors.Is(err, pdfcpu.ErrUnsupportedEncryptionFeature):
		return false, errors.New("不支援此 PDF 的加密格式")
	case err != nil:
		return false, fmt.Errorf("無法讀取 PDF，請檢查檔案是否損毀：%w", err)
	default:
		return doc.Encrypt != nil, nil
	}
}

func unlock(src, password string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	dst := outputName(src)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("無法建立副本：%w", err)
	}
	conf := model.NewStatelessConfiguration()
	conf.UserPW = password
	err = api.Decrypt(context.Background(), in, out, conf)
	if errors.Is(err, pdfcpu.ErrWrongPassword) {
		err = errWrongPassword
	}
	if err = errors.Join(err, out.Close()); err != nil {
		return errors.Join(err, os.Remove(dst))
	}
	return nil
}
