# 變更紀錄

## 未發布

### 修正

- GitHub Actions 發布時改用最新穩定版 Go，移除 `actions/setup-go@v7` 不支援的參數。

## 2026.353.1 — 2026-12-19

### 新增

- 自動掃描執行檔旁與 `files` 內的 PDF，或以 `-path` 指定目錄。
- 建立與補列 TSV 密碼表，依資料列順序繼承密碼。
- 可用 `-pswd` 或 `-password` 指定共用密碼、單行文字檔或自訂 TSV 密碼表。
- 檢查加密狀態，以已知密碼另存解鎖副本，保留原檔與既有輸出。
- 支援 Windows、macOS、Linux 的 x64 與 ARM64 單檔建置。
- 推送至 `master` 並變更版號時，自動建立版本 Tag、打包六個平台版本並發布 GitHub Release。也可手動推送符合程式版號的 Tag 發布。
