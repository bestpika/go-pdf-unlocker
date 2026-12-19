# Go PDF Unlocker

使用已知的開啟密碼，批次將加密 PDF 另存為免輸入密碼的副本。原檔與既有的 `-unlocked.pdf` 均會保留。請只處理有權解密的文件。

## 使用方式

從 [GitHub Releases](https://github.com/bestpika/go-pdf-unlocker/releases) 下載符合系統及處理器架構的壓縮檔並解壓縮，或自行編譯。使用時無須另外安裝 Go 或 PDF 工具。以下以 Windows x64 為例。

1. 將 PDF 放在執行檔旁，或放在執行檔旁的 `files` 資料夾內。
2. 在 PowerShell 執行 `.\go-pdf-unlocker-windows-amd64.exe`。第一次有待處理檔案時，工具會在執行檔旁建立 `passwords.tsv`。
3. 用文字編輯器填寫密碼，保留欄位間的 Tab 字元及密碼開頭的零。
4. 再執行一次相同指令。例如 `帳單.pdf` 成功後，原檔旁會新增 `帳單-unlocked.pdf`。

若要處理其他目錄，執行：

```powershell
.\go-pdf-unlocker-windows-amd64.exe -path "D:\我的帳單"
```

這會遞迴掃描指定目錄，並在該目錄讀寫 `passwords.tsv`。macOS 與 Linux 可執行例如 `./go-pdf-unlocker-linux-amd64 -path ./files`，請依平台換用對應檔名。

## 指定密碼或密碼檔

使用 `-pswd` 或 `-password` 可直接處理整批 PDF，無須建立或填寫密碼表。兩個參數擇一使用，可搭配 `-path`。

```powershell
.\go-pdf-unlocker-windows-amd64.exe -pswd '範例密碼'
.\go-pdf-unlocker-windows-amd64.exe -path "D:\我的帳單" -password '範例密碼'
```

直接提供密碼時完全略過 `passwords.tsv`，不會把密碼寫入表格。密碼錯誤時只回報失敗。**命令列中的密碼可能出現在終端機歷程或系統程序清單。** 也可以指定已存在的密碼檔：

```powershell
.\go-pdf-unlocker-windows-amd64.exe -path "D:\我的帳單" -pswd "D:\私人資料\password.txt"
.\go-pdf-unlocker-windows-amd64.exe -path "D:\我的帳單" -password ".\分組.tsv"
```

- `.tsv`：改用這份表格分組，新增紀錄也補到這份表格。表內檔名仍相對於掃描根目錄。
- 其他檔案：不限副檔名，也可無副檔名。整行 UTF-8 文字就是這批 PDF 的密碼，保留前後空白及開頭的零，行尾可換行。空檔或多行檔會回報錯誤。此模式不讀寫 TSV。

密碼檔的相對路徑以目前工作目錄為準。若參數與已有檔案同名，優先當成檔案。絕對路徑、以 `./` 或 `../` 開頭的路徑以及 `.txt`、`.tsv` 結尾的值，都必須指向現有檔案。密碼本身若符合這些條件，請改存入單行文字檔。

## 密碼表

可以事先準備 `passwords.tsv`，第一次執行就會處理有密碼的檔案。第一列為欄名，後續每列兩欄，以一個 Tab 分隔。空白密碼也要保留分隔字元。

| filename | password |
| --- | --- |
| 01.pdf | ABC123 |
| 02.pdf | |
| files/03.pdf | DEF456 |
| files/04.pdf | |

`01.pdf` 與 `02.pdf` 使用 `ABC123`，`03.pdf` 與 `04.pdf` 使用 `DEF456`。只填第一筆就能讓整份表共用密碼。工具補列時會提示，新增項目接續最後一組密碼。第一組密碼之前的空白列會略過。

**密碼表保留明文密碼，輸出副本也不再需要密碼。** 請妥善保管這些檔案。移動、刪除或重新排序資料列會改變密碼繼承關係。需重新產生副本時，請先移走舊輸出。

## 開發與編譯

使用 Go 1.26 以上、PowerShell 7 和 [pdfcpu](https://github.com/pdfcpu/pdfcpu) v0.16.4。首次建置需要下載 Go 模組。

```powershell
go test ./...
go vet ./...
./build.ps1
```

`dist/` 會產生 Windows、macOS 和 Linux 各 `amd64` 與 `arm64` 的執行檔。`amd64` 適用 Intel 或 AMD x64，Apple Silicon 請選 `darwin-arm64`。

## 自動發布

GitHub Actions 支援兩種發布方式：

- **推送至 `master`**：更新 `main.go` 的 `const version`，在 `CHANGELOG.md` 加入對應版本的說明。程式與文件可分開提交，請一起推送。推送前後版號不同時，工作流程會建立 `v` 加版號的 Tag 並發布。版號不變時略過。
- **手動推送版本 Tag**：在要發布的提交建立並推送 Tag，無須再次升版。該提交須包含發布工作流程，Tag 須與程式版號相符。例如發布 `2026.353.1`：

  ```powershell
  git tag v2026.353.1
  git push origin v2026.353.1
  ```

兩種方式都會先檢查變更紀錄、執行測試及編譯。每個版本提供六個壓縮檔：Windows 使用 ZIP，macOS 與 Linux 使用 tar.gz。每個壓縮檔只含該平台的執行檔。

若上傳中斷，請在 GitHub Actions 重新執行原本失敗的工作流程。已發布的版本會略過，既有 Tag 不會被移動。

詳見[專案規格](SPEC.md)與[變更紀錄](CHANGELOG.md)。
