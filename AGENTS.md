# AGENTS.md — omarchy-rime-go

## 專案結構

本倉庫包含兩個專案：

1. **Qt 6 / QML 主控台應用**（原有） - `src/`, `tests/`, `build/omarchy-rime-go`
   - 內嵌 `librime` 的測試台與主控台
   - 已完成功能：組字、候選字、方案切換、Quickshell 整合、主題/語言跟隨

2. **Go 輸入法守護程式**（新增） - `cmd/omarchy-rime/`, `internal/`
   - 目標：取代 `fcitx5`，支援 Wayland + X11 全域輸入
   - 架構遵循 `SKILLS.md`：`internal/rime`, `internal/backend`, `internal/quickshell`
   - 狀態：Wayland `input-method-v2` 與 X11 XIM 兩個後端都已實作並實測通過

## 開發與測試指令

### Qt 主控台
- 建置：`./bin/build`
- 單元測試：`./bin/test`
- 安裝：`./bin/install`

### Go 守護程式
- 建置：`./bin/build-go`（或 `go build -o build/omarchy-rime ./cmd/omarchy-rime`）
- 測試：`./bin/test-go`（或 `go vet ./... && go test ./...`）
- 執行（前景）：`./build/omarchy-rime --foreground`
- 執行（守護程式）：`./build/omarchy-rime`
- 參數：
  - `--version` 顯示版本
  - `--shared-dir` Rime 共用資料目錄（預設 `/usr/share/rime-data`）
  - `--user-dir` Rime 使用者資料目錄（預設 `~/.local/share/omarchy-rime/rime`）
  - `--state-path` Quickshell 狀態檔路徑（預設 `/dev/shm/omarchy-rime-go-bar.json`）；
    `--waybar-path` 仍可接受但已棄用
  - `--dbus` / `--dbus-name` 是否發布 fcitx D-Bus controller（預設開，名稱 `org.fcitx.Fcitx5`）
  - `--redeploy` 要求執行中的守護程式重新部署並結束（主控台「重新部署」按鈕使用）
  - `--from <dir>` 與 `--redeploy` 併用：先把 `<dir>` 的設定檔同步進守護程式的
    使用者目錄（`internal/configsync`，較新者勝、不刪檔），再重新部署
  - `--select <n>` 提交目前頁第 n 個候選並結束（列上點擊候選使用；
    上屏文字經 `CommitText` 送給聚焦客戶端，Wayland/X11 都要排隊到事件迴圈送出）
  - `--page next|back` 翻候選頁並結束（列上滾輪換頁使用；沒有組字時是 no-op）
  - `--toggle-ascii` 要求執行中的守護程式切換中／英模式並結束（列上「中／英」按鈕左鍵使用；
    進入英文模式時清空組字，preedit 在下一輪事件迴圈重新整理）
  - `--wayland` / `--x11` 啟用或停用個別後端
  - `--foreground` 前景執行（預設為守護程式模式）
  - `--no-inline` 不把組字（preedit）內聯顯示在聚焦客戶端（等同 `--set-inline off`）。
  - `--set-inline <mode>` 切換執行中守護程式的內聯顯示模式並持久化後結束：
    `off`（不顯示，省 input-method 往返延遲）、`composition`（顯示原始輸入碼，默認）、
    `preview`（顯示轉換預覽，對齊 ibus-rime 的 preedit_style）。守護程式存於
    `~/.config/omarchy-rime-go/config.json`，主控台的內聯顯示下拉選單即走此路徑。
- 診斷：`OMARCHY_RIME_DEBUG=1` 會印出按鍵、組字與 XIM 訊息

## 架構總覽

```
omarchy-rime-go/
├── cmd/omarchy-rime/          # Go 守護程式入口
│   └── main.go
├── internal/
│   ├── rime/                  # librime cgo 封裝
│   │   └── engine.go
│   ├── backend/               # 輸入法後端
│   │   ├── backend.go         # 介面定義
│   │   ├── keys.go            # 共用 keysym / 修飾鍵工具
│   │   ├── wayland.go         # Wayland input-method-v2
│   │   ├── wayland_popup.go   # caret 候選卡同步（bar.json／主題輪詢、引擎狀態 → 原生 popup）
│   │   ├── wayland_c.{c,h}    # Wayland 協定實作（鍵盤抓取、preedit、上屏、原生 caret popup）
│   │   ├── x11.go             # X11 XIM（Go 側）
│   │   ├── x11_c.{c,h}        # XIM 伺服器（xcb-imdkit、xkbcommon-x11）
│   │   └── protocol/          # Wayland 協定 XML 與產生器（含 fractional-scale-v1、viewporter）
│   ├── barcfg/                # bar.json 讀取與 candidateWindow 模式正規化
│   ├── popupstyle/            # caret 候選卡主題色／字型／圓角解析（與 Quickshell 對齊）
│   ├── lock/                  # 單一實例鎖（flock）
│   ├── fcitx/                 # fcitx D-Bus controller（Quickshell 方案指示器）
│   ├── control/               # 主控台 → 守護程式的重新部署 D-Bus 介面
│   └── quickshell/            # Quickshell JSON 狀態
│       └── state.go
├── src/                       # Qt 主控台原始碼
├── tests/                     # Qt 單元測試
└── configs/quickshell/copy0401.rime-go  # Quickshell bar widget
```

## Wayland / X11 後端的重要約定

1. **只在啟用時抓鍵盤**：`zwp_input_method_keyboard_grab_v2` 於 `activate`（`done` 事件後）建立、
   於 `deactivate` 釋放。若無條件抓取，Hyprland 會把全部按鍵送給 Wayland 輸入法，
   XWayland 視窗就收不到按鍵，XIM 也就沒有事件可處理。
   這與 fcitx5 的實作相同（`pendingActivate_` / `pendingDeactivate_` 在 `done` 時套用）。
2. **XIM 需要回饋陣列**：GTK3 的 `im-xim` 模組會直接讀取 `XIMText->feedback[i]`，
   若伺服器送「no feedback」狀態會讓客戶端當掉。送 preedit 時必須附上每個字元一筆的
   feedback 陣列（`XCB_XIM_UNDERLINE`）。
3. **游標位置單位不同**：Wayland 的 `set_preedit_string` 用位元組位移，XIM 的 caret 用字元數；
   Rime 的 `cursor_pos` 是位元組位移，X11 後端需自行換算。
4. **修飾鍵遮罩**：X11 的 `Mod2`（NumLock）只是切換鍵盤配置，送給 Rime 會破壞按鍵比對，
   `rime_mask()` 只回報 Shift / Lock / Ctrl / Alt / Super。
5. **ASCII 模式共用**：兩個後端共用同一個 Rime session，切換狀態一律從引擎讀取
   （`Engine.ToggleASCII()`），不要各自快取。
6. **librime 同步會摧毀 session**：`RimeSyncUserData()` 內部會呼叫 `CleanupAllSessions()`，
   所有 session 都會失效（之後 `RimeProcessKey` / `RimeGetStatus` 一律回傳 false）。
   因此 `Engine.SyncUserData()` 必須在同步後重建 session，並還原方案與 ASCII 模式；
   `Engine.ProcessKey()` 也會用 `ensureSession()` 檢查 session 是否還在。
7. **單一實例鎖**：`librime` 對使用者詞典加鎖，兩個程序共用同一個使用者資料目錄會互撞。
   `internal/lock` 以 `flock` 對 `$XDG_RUNTIME_DIR/omarchy-rime-$UID.lock` 加鎖，
   第二個實例會直接結束並印出訊息。
8. **環境變數**：`scripts/takeover.sh` 只寫 `XMODIFIERS=@im=omarchy-rime` 並清掉
   `QT_IM_MODULE` / `SDL_IM_MODULE`。**不可**設定 `GTK_IM_MODULE=xim`：
   GTK3 在 Wayland 上會因此強行載入 XIM 模組而失去輸入法（`Loading IM context type 'xim' failed`）。
   GTK3 會自行在 X11 選 XIM、在 Wayland 選 text-input-v3。
9. **Qt6 在 X11 上不使用 XIM**：Qt6 的 X11 平台插件不會把按鍵送給 XIM 伺服器，
   與 fcitx5 的行為相同（實測 `QT_IM_MODULE=xim` 時按鍵仍直接進入欄位）。
10. **Quickshell 透過 fcitx D-Bus 讀狀態**：Omarchy v4 的列沒有 Waybar custom module，
    `Commons/InputMethodState.qml` 會連到 `org.fcitx.Fcitx5` 的
    `org.fcitx.Fcitx.Controller1`，`Super + I` 也走同一個介面。`internal/fcitx` 必須維持
    `CurrentInputMethodInfo` 的回傳順序（索引 4 是標籤、5 是語言），並以**多個回傳值**
    而非單一 struct 回傳，否則 godbus 會多包一層 struct，`indicator.py` 會取不到欄位。
    `InputMethodGroupInfo` 要用 `[]GroupMethod` 才會是 `a(ss)`。
    fcitx5 仍在執行時 `RequestName` 會失敗（`ErrNameTaken`），守護程式只記錄警告，
    不影響輸入；接管腳本會先停掉 fcitx5。
11. **重新部署要跨行程**：主控台內嵌自己的 librime，「重新部署」只會更新主控台行程的組態。
   完成後主控台會執行 `omarchy-rime --redeploy --from <主控台使用者目錄>`，透過 `internal/control`
   （`org.omarchy.Rime` / `/org/omarchy/Rime`）請守護程式：先用 `internal/configsync`
   把主控台目錄的設定檔同步到守護程式目錄（較新者勝、不刪檔），再呼叫 `Engine.Reload()`：
   重新執行 maintenance、丟棄已被移除的方案、重建 session，並清掉 fcitx 的方案快取。
   兩個目錄不能合併——兩個 librime 行程不能共用 userdb——所以「設定檔同步」是唯一
   讓兩邊一致的方式；`*.userdb/`、`user.yaml`、`installation.yaml`、`sync/`、`build/`
   是各目錄自己的狀態，同步時必須略過。
12. **libwayland / Xlib 連線只有事件迴圈能碰**：`omarchy_im_*`、`omarchy_x11_*` 的
    呼叫都在後端的 poll 迴圈 goroutine 上。需要從外面（D-Bus handler）送資料時，
    排入 backend 的佇列（`CommitText`），由迴圈下一輪送出（≤100 ms），不可直接跨執行緒呼叫。
13. **fcitx5 的 unit 是 `Restart=always`**：只 `disable` 不夠，它每兩秒重啟一次，
   會在守護程式重啟的空檔把 Wayland 席位搶走（實測發生過）。`takeover.sh` 必須
   `mask` 該 unit 並把 `~/.config/autostart/org.fcitx.Fcitx5.desktop` 覆寫成
   `Hidden=true`；`restore-fcitx5.sh` 負責 unmask 與移除覆寫。席位被搶時守護程式
   退避重試，並把狀態檔寫成 `class: "error"`，讓列上小工具隱藏而不是顯示過期內容。
14. **釋放 Wayland grab 要清 virtual keyboard 狀態**：virtual keyboard 在 compositor 中有獨立狀態。`release_keyboard()` 必須補送仍按下的已轉發按鍵的 release，並把 depressed／latched modifiers 歸零（保留 locked 與 group）；只清 `vk_mods_valid` 會讓客戶端的 Ctrl 偶爾卡住。
15. **Rime 總頁數不能用 `menu.num_candidates`**：它是目前頁候選數。完整總數用 `candidate_list_begin/next/end`，在 `internal/rime` 與 Qt 主控台都一樣；候選清單隨組字改變時才重算。
16. **Quickshell 外掛更新要換 URL**：shell 以檔案 URL 快取已載入的元件，這個 Qt
   版本沒有 `Qt.clearComponentCache()`（實測 `typeof Qt.clearComponentCache === "undefined"`），
   覆寫 `BarWidget.qml` 不會讓新程式上列，改檔名也會因 Quickshell 的目錄快取報
   `File name case mismatch`。`scripts/install-quickshell-widget.sh` 因此把外掛裝到
   `~/.config/omarchy/plugins/copy0401.rime-go-<BarWidget.qml 內容雜湊>/`，
   manifest id 維持 `copy0401.rime-go`（bar layout 不變），安裝時刪除其他
   `copy0401.rime-go*` 舊目錄。

17. **被 Rime 消耗的按鍵以 keycode 追蹤 release**：`swallowedKeys`（`internal/backend/swallow.go`）
    是 `map[uint32]struct{}` 集合，兩個後端都以**硬體 keycode** 記錄／匹配。X11 後端不能用
    keysym——它隨 Shift 等修飾鍵狀態變化（按 Shift+a、先鬆 Shift，release 的 keysym 會變成
    `a` 而非 `A`），條目匹配不上就會把沒有配對 press 的 release 轉發給客戶端。

18. **修飾鍵 mask 直傳 librime，唯 Super 需換位**：librime 的 `RimeModifier`
    （key_table.h）採 X11 位序——Shift 1<<0、Lock 1<<1、Control 1<<2、Alt/Mod1 1<<3、
    Mod4 1<<6，所以兩個後端產生的 X mask 可直傳 `RimeProcessKey`。例外是 Super：
    librime 的 `KeyEvent::super()` 與綁定語法 "Super+…" 用 `kSuperMask`（1<<26）而非
    X 的 Mod4（1<<6），不換位的話 Super+字母會被 speller 當普通字母吃進組字，
    系統快捷鍵到不了客戶端。`internal/rime` 的 `translateXMask()` 負責換位，
    `MaskRelease` 也是 librime 的 1<<30（不是 X 的 1<<31）。

19. **keysym 原樣傳給 Rime，不可轉小寫**：xkb 對 Shift+a 回報大寫 keysym 'A'，兩個
    後端原樣（'A'＋Shift mask）傳 `RimeProcessKey`。注音的
    `alternative_select_keys: ABCDEFGHIJ` 只匹配大寫 keysym——Shift+a 選第一個候選；
    若降級成 'a'+Shift 會輸入注音 ㄇ。拼音方案收到 'A' 會開 uppercase recognizer
    （與實體鍵盤行為一致）。主控台 `src/keymap.cpp` 已對齊此行為；
    早期把大寫轉小寫的 `NormalizeKeysym` 已刪除，勿再加回。

20. **選字鍵確認後立即上屏**：select key（數字或 `alternative_select_keys`）會把候選
    清空、把選中的文字留在組字裡等下一鍵——注音下下一碼會直接黏在後面
    （「人啊ㄖ」看起來像多了一碼）。`Engine.ProcessKey` 記住 `hadCandidates`，
    消耗鍵把候選清空且 preedit 非空時自動 `api_commit_composition`。
    重置點：TakeCommit 有內容、ClearComposition、CommitComposition、createSession。

21. **Wayland 合成 repeat**：Wayland grab 內 compositor 不重複被 Rime 消耗的鍵，
    由 C 層計時器（`wayland_c.c` 的 `fire_repeat`）做長按重複，`handleKey` 在消耗分支
    `set_repeat_consumed(key, 1)` 武裝。**commit 或組字清空時必須 `disarm_repeat()`**
    （`applyContext` 的 TakeCommit 有內容與 preedit 為空兩分支都有）——不然計時器會在
    commit 前後持續發合成鍵，剛輸入的字馬上被刪（早期實測即此 bug，曾一度整段停用）。
    未消耗的鍵（轉發給客戶端）、修飾鍵、切換快捷、密碼欄位一律不武裝。

22. **Wayland 連線中斷要重連**：`omarchy_im_poll` 回傳負值代表 Wayland 連線已斷（protocol
    error、compositor 重啟等）。`WaylandBackend.loop` 會呼叫 `reconnect()`：丟棄舊 `im`、
    清掉 per-connection 狀態（`active`、`havePreedit`、`swallowed`、`pendingCommit`），
    再以 0.5s→10s 指數退避重連；`b.im` 只在事件迴圈 goroutine 存取。不要改成直接
    `os.Exit`——前景模式（`--foreground`）會整個死掉，且會連帶中斷 XIM。

23. **content_type / surrounding_text 是 double-buffered**：`input-method-v2` 的
    `surrounding_text`、`content_type`、`text_change_cause` 事件只改 pending 狀態，
    要到下一個 `done` 才生效（`wayland_c.c` 的 `im_done`），所以 C 側把 pending 與
    現值分開存放，`text_change_cause` 套用後要歸零。`im_activate` 會清掉上一欄位的
    context（compositor 只在值變動時重送，不清會把前一個欄位的密碼狀態帶進新欄位）。
    `SensitiveContent()`（`wayland.go`）依 fcitx5 的規則判斷密碼欄位：`hidden_text`
    hint 或 password／pin purpose；**只有 `sensitive_data` 不算**，因為它涵蓋仍可見的
    欄位。命中時直接轉發按鍵、不送 preedit，並清掉組字。`change_cause == other`
    代表客戶端自己的文字變了（GTK 在 enable／reset 時也送），此時丟棄組字。

24. **Wayland caret 候選窗由守護程式原生繪製**：Hyprland 只在 IME popup surface
    已 map（有 shm buffer）時送 `text_input_rectangle`；payload 是 popup surface
    相對座標。候選卡由 `wayland_c.c` 以 cairo + Pango 畫進 shm buffer，並用
    `wp_fractional_scale_manager_v1` + `wp_viewporter` 對齊 monitor scale
    （buffer 像素 = ceil(logical × scale)，viewporter source = logical × scale、
    destination = logical；無 viewporter 時強制 scale 1）。主題色／字型／圓角由
    `internal/popupstyle` 讀 Omarchy theme，再疊加 `~/.config/omarchy/shell.toml`；
    設定（`bar.json`、theme、`hyprctl` rounding）由 `wayland_popup.go` 在事件迴圈
    輪詢重載。Wayland caret 模式的小工具不渲染；X11 由 `x11_c.c` 的
    `update_caret()` 在 `SET_IC_FOCUS`／`SET_IC_VALUES`／`RESET_IC`／按鍵事件時讀取
    XIM preedit 的 `XNSpotLocation`，用 `xcb_translate_coordinates` 換算成根座標，
    經狀態檔 `caret`/`caretX`/`caretY`/`caretW`/`caretH` 交給小工具在游標下方繪製
    同一張候選卡（`caretInWidget`）；焦點離開或客戶端未回報 spot 時 `caret` 為 false，
    小工具退回 docked，**不可**用跟隨滑鼠假裝 caret。GTK 每次重繪都會送一樣的
    `XIM_SET_IC_VALUES`，C 層以視窗＋spot 快取避免重複的同步 roundtrip。

## 給 Agent 的工作規範

0. **QML 修改先過語法檢查**：`./bin/build` 會先跑 `scripts/check-qml.sh`。QML 文件只能有一個根物件；不要把多個 `Component`／`Item` 放在 `ApplicationWindow` 後面。自訂元件應拆成獨立 `.qml` 檔並加入 `resources.qrc`。修改後必須實際啟動主控台，不能只看編譯成功。
1. **先寫可測邏輯**：`internal/rime` 的 cgo 封裝、`internal/quickshell` 的 JSON 序列化都要有測試覆蓋。
2. **小步迭代**：每次變更控制在單一模組，完成後跑 `go build` 和測試。
3. **cgo 生命週期**：`RimeApi` 的 context、status、commit 取得後必須配對 `free_*`；`RIME_STRUCT_INIT` 不可省略。
4. **librime 初始化順序**：
   - `api_initialize` → `api_setup` → `api_start_maintenance(full_check=true)` → 等待 `is_maintenance_mode` 為 false → `api_join_maintenance_thread`
   - 這樣才能正確載入 schema list
5. **單一序列化工作者**：`Engine` 內部用 `sync.Mutex` 序列化所有 `librime` 操作，降低併發風險。
6. **回報重點**：修改完成時，簡述更動檔案、`go build` 結果、以及仍需在實際 Wayland/X11/Quickshell 環境人工實測的項目。

## 手動驗證清單

- [x] `go build -o build/omarchy-rime ./cmd/omarchy-rime` 成功
- [x] `go vet ./... && go test ./...` 全部通過
- [x] `./build/omarchy-rime --foreground` 能列出 8 個 schema
- [x] Quickshell 狀態檔 `/dev/shm/omarchy-rime-go-bar.json` 產生合法 JSON
- [x] Wayland 環境下輸入法可被啟用／停用，按鍵會被攔截並轉發未消耗的按鍵
- [x] Wayland 環境下輸入 `nihao` + 空白可上屏「你好」，`Ctrl+Space` 可切換 ASCII 模式
- [x] X11 環境下 XIM 伺服器註冊成功，GTK3 客戶端可顯示 preedit 並上屏「你好」
- [x] X11 環境下 `Ctrl+Space` 可切換 ASCII 模式，未消耗的按鍵會轉發給客戶端
- [x] `scripts/takeover.sh` 可停用 `fcitx5`、啟用 `omarchy-rime.service` 並寫入 environment.d；
      fcitx5 停止後守護程式會自動取得 Wayland 的輸入法席位
- [x] 只有 `XMODIFIERS` 時 GTK3（X11）會自動選用 XIM，GTK3（Wayland）會自動選用 text-input-v3
- [x] 第二個守護程式實例會因為單一實例鎖而結束，不會與 librime 搶使用者詞典
- [x] 週期性同步使用者資料後仍可正常輸入（librime 同步會摧毀 session）
- [x] `org.fcitx.Fcitx5` D-Bus controller 可被 `indicator.py` 讀取（methods / current / label）
- [x] `omarchy-input-method cycle`（Super + I）可切換 Rime 方案，狀態檔同步更新
- [x] Quickshell bar widget 組字時顯示中／英徽章與候選字（不顯示組字碼）
- [x] `omarchy-rime --redeploy --from <主控台目錄>` 會同步設定檔並重新部署；
      改主控台的 `default.yaml` 後列上方案清單立即改變
- [x] `omarchy-rime --redeploy` 會讓守護程式重新部署；移除方案後列上清單與 session 立即更新
- [x] 候選字固定顯示在列上小工具（「中 │ 1 你好  2 妳好…」），即時鍵入即時更新
- [x] 候選字、選字標籤與頁數提示全部**黑色**；被選中的候選字加底線（不用粗體），
      顯示方案的選字標籤（`alternative_select_keys` 時為 a s d f…）與 `‹N›` 換頁指示
- [x] 長按 Backspace／方向鍵連續輸入：被消耗的鍵經 C 層合成計時器重複，
      commit／組字清空後 `disarm_repeat()` 停止，不再誤刪剛輸入的字
- [x] `omarchy-rime --select <n>` 點擊候選直接上屏、`--page next|back` 滾輪換頁
      （沒有組字時 `--page` 是 no-op）
- [x] 列上「中／英」按鈕左鍵可切換中／英模式（`--toggle-ascii`）、右鍵開主控台
- [x] 候選視窗六模式（`bar.json` 的 `candidateWindow`，主控台「候選視窗」六選一）：
  - `bar`：候選字與頁碼留在列上（原行為）
  - `docked`：組字時在屏幕下方中央浮出固定候選窗，組字結束自動隱藏；
        窗內點候選可上屏、滾輪換頁；中／英按鈕永遠留在列上
  - `top`：組字時在屏幕頂部中央浮出固定候選窗，其餘同 `docked`
  - `floating`：候選窗跟隨游標（每 100 ms 輪詢 `hyprctl cursorpos`；
        Quickshell 0.3.2 不轉發 cursorMove rawEvent），多螢幕時跟隨游標所在螢幕
  - `caret`：跟隨文字游標；Wayland 由守護程式在 input-method popup surface
        原生繪製（cairo + Pango、主題色／圓角／字型、fractional scale、
        點擊選字、滾輪換頁）；X11 由 XIM `XNSpotLocation` 取得游標位置，
        小工具在游標下方繪製候選卡，未回報位置時退回 `docked`
  - `none`：候選視窗均不顯示，只保留列上的中／英按鈕
- [x] `caret` 候選窗在真實 Hyprland 桌面顯示於文字游標旁（截圖確認位置、主題色、
      全黑文字、選中底線、頁碼，高 DPI 清晰）
- [x] `caret` 模式在 X11/XIM 依文字游標定位：GTK3（X11）在 Hyprland/Xwayland 下
      組字時，XIM spot location 換算的根座標與游標一致，候選卡顯示在輸入框游標下方；
      未回報 spot 時退回 docked
- [ ] `docked`／`floating` 候選窗在多螢幕、不同縮放（DPR）下實際人工實測
- [x] fcitx5 搶走席位或守護程式停止時小工具隱藏（`class: "error"`），恢復後重現
- [x] `takeover.sh` mask fcitx5 後，fcitx5 不再每兩秒重啟搶席位
- [x] `--no-inline` 關閉內聯後，preedit 不再送給客戶端；列上小工具只顯示中／英狀態與候選字
- [x] 密碼欄位（`hidden_text`／password purpose）按鍵原樣轉發、不組字、preedit 不外洩；
      一般欄位恢復組字；組字中切到密碼欄位會丟棄組字
- [x] 客戶端回報 `change_cause=other`（外部改動游標前後文字）時丟棄組字，
      切換視窗再回來不會殘留前一個欄位的組字
- [x] 長按 Backspace／方向鍵連續刪除：被消耗的鍵重複發送，commit／組字清空後
      `disarm_repeat()` 停止，不會誤刪剛輸入的字
- [x] `omarchy-rime-restart-xcompose` 取代接管後的 `omarchy restart xcompose`
      （後者最後一步 start fcitx5 會因 unit 被 mask 而失敗）
- [ ] 登出／重新登入後確認 X11 環境變數與列上狀態（environment.d 只對新 session 生效）