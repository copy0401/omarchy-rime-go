---

### `SKILL.md`

```markdown
---
name: omarchy-rime-go
description: 協助開發、除錯與維護以 Go + librime 實作、支援 Wayland 與 X11 並整合 Omarchy Quickshell 候選字顯示的輸入法專案。當使用者要修改 Go Rime 引擎封裝、Wayland/X11 輸入後端、按鍵映射、記憶體管理或 Quickshell 狀態推送時使用。
---

# Omarchy Rime (Go) 開發與維護規範

## 專案定位與核心原則

本專案目標是以 **Go** 建立一個輕量、可維護的 Rime 輸入法守護程式，替代 `fcitx5`，同時支援 **Wayland** 與 **X11**，並將組字區與候選字推送至 **Omarchy（Hyprland + Quickshell）**。

修改或新增程式碼時，請遵守以下原則：

1. **分層解耦**：
   - `internal/rime` 只負責 `librime` 狀態與按鍵轉換，不直接耦合 Wayland、X11 或 Quickshell 細節。
   - `internal/backend` 負責協定事件收發與文字上屏／組字更新。
   - `internal/quickshell` 負責將組字區與候選字格式化為 JSON，供 Quickshell bar widget 以 `FileView` 監看。
   - `internal/fcitx` 提供 `org.fcitx.Fcitx.Controller1` D-Bus 介面，讓 Quickshell 內建的鍵盤配置小工具顯示目前 Rime 方案。
   - `internal/control` 提供 `org.omarchy.Rime` D-Bus 介面：主控台「重新部署」後以
     `omarchy-rime --redeploy --from <主控台目錄>` 通知守護程式，守護程式先用
     `internal/configsync` 同步設定檔（較新者勝、不刪檔）再 `Engine.Reload()`。
     兩個目錄不能共用（userdb 有檔案鎖），同步是兩邊一致的唯一手段。
2. **cgo 生命週期與記憶體安全**：
   - 凡透過 `C.CString` 配置的字串，使用完畢後必須 `defer C.free(unsafe.Pointer(...))`。
   - 呼叫 `RimeGetCommit` 或 `RimeGetContext` 後，必須確保呼叫 `RimeFreeCommit` 或 `RimeFreeContext`。
   - 避免在 `cgo` 回呼中直接操作複雜的 Go 介面或長期持有 C 指標。
3. **單一序列化工作者（Single-Writer / Event Loop）**：
   - 將 `librime` 會話操作序列化於單一 goroutine（透過 channel 傳遞按鍵與狀態查詢），降低 `librime` 內部狀態與 C 結構體的併發風險。

## 常見開發工作流程

### 1. 調整按鍵處理或候選字輸出
1. 確認按鍵 keysym 與修飾鍵（Shift、Ctrl、Alt、Release 旗標）如何映射到 `librime` 的 `process_key` 參數。
2. 取得 `commit`、`preedit` 與 `candidates`（含 `highlighted_candidate_index`）。
3. 更新 Quickshell 狀態 JSON（`candidates`、`highlight`、`selectLabels`、`pageSize`、`page`、`lastPage` 都要帶，列上小工具靠它們標記選中候選與換頁）；Quickshell 以 `FileView` 監看檔案，不需要 real-time signal。
4. 列上互動走 `org.omarchy.Rime`：`--select <n>`（點擊候選上屏）、`--page next|back`（滾輪換頁）、
   `--toggle-ascii`（點「中／英」按鈕切換中／英模式）。跨執行緒不可直接呼叫 `omarchy_im_*` / `omarchy_x11_*`，
   要經過 backend 的 `CommitText` 佇列由事件迴圈送出。

### 2. 調整 Wayland 後端
- 檢查 `zwp_input_method_v2` 的 `activate` / `deactivate` / `done` 序號（`serial`）同步邏輯。
- 確認未被 Rime 攔截的按鍵（如方向鍵、功能鍵或英數直出鍵）能正確透過虛擬鍵盤或原事件路徑送出，避免吞鍵。

### 3. 調整 X11 後端
- 確認 `XMODIFIERS` 名稱與 XIM 服務名稱一致。
- 檢查 X11 / Xwayland 視窗在組字與上屏時的編碼轉換（UTF-8 與 Compound Text / 字串送出）是否正確。

## 除錯與驗證清單

- 編譯檢查：`go vet ./... && go build ./...`
- 執行期檢查：
  - 確認 `fcitx5` 已停止且未搶占輸入焦點。
  - 測試中英切換、組字預覽（`preedit`）、候選字選字與上屏（`commit`）。
  - 測試 Quickshell 狀態 JSON 是否合法（`text`、`alt`、`tooltip`、`class`、`preedit`、`candidates`、`schema`）。
  - 以 `busctl --user call org.fcitx.Fcitx5 /controller org.fcitx.Fcitx.Controller1 CurrentInputMethodInfo` 確認 D-Bus controller。
  - 更新 Quickshell 外掛後要重跑 `omarchy-rime-quickshell`：shell 以檔案 URL 快取元件，
    安裝腳本會換到新的內容雜湊目錄，Quickshell 才會載入新程式。
  - 長時間連續打字後觀察記憶體占用是否穩定無洩漏。
