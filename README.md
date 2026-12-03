# omarchy-rime-go

**Rime 輸入法主控台**，為 Omarchy（Hyprland + Quickshell）而寫的 Qt 6 / QML 桌面應用。
它直接連結 `librime`，在同一個視窗裡提供真實的 Rime 組字、候選字、上屏、方案切換與部署，
並把輸入狀態發布給 Quickshell。介面跟隨 Omarchy 主題與語言即時切換，鍵盤優先。

同 repo 內另有 `omarchy-rime` 守護程式（Go + cgo）：它是真正的全域輸入法，
以 Wayland `input-method-v2` 與 X11 XIM 兩個後端取代 `fcitx5`。

![Rime 輸入法主控台（淺色）](docs/screenshot-light.png)

![Rime 輸入法主控台（深色）](docs/screenshot-dark.png)

> **目前的定位**：Qt 主控台是 `librime` 的可操作測試台（console / bench）；
> `omarchy-rime` 守護程式則負責全域焦點，兩者共用同一套 Rime 引擎封裝與 Quickshell 契約。
> 全域輸入已可由 `omarchy-rime` 接管（Wayland 與 X11／Xwayland 皆已實測），
> `scripts/takeover.sh` 可停用 `fcitx5` 並切換環境變數。

## 功能

- **真實的 Rime 引擎**：內嵌 `librime`，不是模擬輸入。組字、候選、選字、上屏、換頁、ASCII 模式都是引擎實際行為。
- **方案切換與部署**：列出 `rime-data` 中可用的方案，記住上次選擇；可重建使用者詞典。
- **跟隨 Omarchy**：深／淺色模式、強調色、圓角、語言（`zh-TW` / `zh-CN` / `en`）即時跟隨，無需重啟。
- **Quickshell 整合**：以 JSON 發布 `text`、`alt`、`tooltip`、`class`（`idle` / `composing` / `ascii` / `error`）與 `preedit`、`candidates`、`schema`；Quickshell 以 `FileView` 監看狀態檔。
- **工作階段診斷**：顯示 Wayland / X11、桌面名稱、`fcitx5`、Quickshell 與 Rime 守護程式是否執行。
- **鍵盤優先**：`Space` 上屏、`1–9` 選字、`←` `→` 換頁、`Esc` 清除、`F1` 說明、`Ctrl+Q` 離開。

## 全域輸入法守護程式 `omarchy-rime`

守護程式以 Go 撰寫，透過 cgo 呼叫 `librime`，並實作兩個輸入後端：

| 後端 | 協定 | 適用 |
| --- | --- | --- |
| Wayland | `zwp_input_method_manager_v2`（input-method-v2）+ `zwp_virtual_keyboard_v1` | 原生 Wayland 程式（Hyprland 視窗、GTK4、Qt6 Wayland） |
| X11 | XIM（`xcb-imdkit`）+ `xkbcommon-x11` | X11 與 Xwayland 程式（GTK3、Qt5/Java 等） |

行為：

- 只有在輸入法被啟用（`activate`）時才抓取鍵盤，停用時立刻交還鍵盤，
  因此 Wayland 與 X11 視窗不會互相搶按鍵。
- Rime 消耗的按鍵會更新 preedit 或上屏；未消耗的按鍵會轉發回客戶端（Wayland 走虛擬鍵盤，X11 走 XIM）。
- `Ctrl+Space` 在中文與 ASCII 模式之間切換，兩個後端共用同一個 Rime session，狀態一致。
- XIM 伺服器名稱為 `omarchy-rime`，客戶端以 `XMODIFIERS=@im=omarchy-rime` 連線。
- 同一時間只允許一個實例（`flock`），避免與 `librime` 爭用使用者詞典；
  若 `fcitx5` 還在執行，守護程式會等待 Wayland 席位，直到對方離開才自動接管。
- 實作 fcitx 的 `org.fcitx.Fcitx.Controller1` D-Bus 介面，因此 Omarchy Quickshell
  內建的鍵盤配置小工具會顯示目前方案，`Super + I` / `Super + Shift + I` 可直接切換方案。
- 主控台的「重新部署」會先在自己的引擎部署，再以 `omarchy-rime --redeploy --from <主控台目錄>`
  通知執行中的守護程式：守護程式先把主控台目錄的設定檔同步過來，再重新部署，
  新增或移除的方案、詞典與設定因此會立即反映到全域輸入法與列上指示器。
  守護程式完成後會丟棄已移除的方案並重建 session。
- 若 Wayland 席位被其他輸入法搶走（例如 fcitx5 `--replace`），守護程式會退避重試；
  期間狀態檔寫成 `class: "error"`，列上小工具隨之隱藏，搶回席位後自動恢復。
- `takeover.sh` 會 mask `omarchy-fcitx5.service` 並把 XDG autostart 的 fcitx5 項目
  覆寫成 `Hidden=true`：fcitx5 的 unit 是 `Restart=always`，只 disable 的話它每兩秒
  重啟一次，會在守護程式重啟的空檔把輸入法席位搶回去。`restore-fcitx5.sh` 會
  unmask 並移除 Hidden 覆寫。

```sh
./bin/build-go                       # go build -o build/omarchy-rime ./cmd/omarchy-rime
./bin/test-go                        # go vet ./... && go test ./...
OMARCHY_RIME_DEBUG=1 ./build/omarchy-rime --foreground
```

接管 `fcitx5`：

```sh
./scripts/takeover.sh     # 停用 fcitx5、啟用 omarchy-rime.service、寫入 environment.d
./scripts/restore-fcitx5.sh
```

使用者安裝（`./bin/install`）之後，同樣的腳本會安裝為
`~/.local/bin/omarchy-rime-takeover` 與 `~/.local/bin/omarchy-rime-restore-fcitx5`，
腳本會自行找到 `~/.local/bin/omarchy-rime`。接管時也會一併安裝 Quickshell 列上的
Rime 小工具（`omarchy-rime-quickshell`，可單獨執行）。

`takeover.sh` 寫入 `~/.config/environment.d/90-omarchy-rime.conf`：

| 變數 | 值 | 原因 |
| --- | --- | --- |
| `XMODIFIERS` | `@im=omarchy-rime` | X11 / Xwayland 程式連到我們的 XIM 伺服器 |
| `QT_IM_MODULE` | （清空） | Omarchy 原本指向 `fcitx`，清空後 Qt 才會改用 Wayland text input |
| `SDL_IM_MODULE` | （清空） | 同上 |
| `GTK_IM_MODULE` | 不設定 | 設定成 `xim` 會讓 GTK3 在 Wayland 上失去輸入法；GTK3 會自行選擇 |

Wayland 端不需要任何環境變數，重新登入後即可完全生效。

## 鍵盤操作

| 按鍵 | 動作 |
| --- | --- |
| 字母 / 數字 | 送給 Rime 組字（拼音、注音、倉頡等依方案而定） |
| `Space` | 上屏目前候選字；沒有組字時輸入空格 |
| `1`–`9` | 選擇候選字 |
| `←` / `→` | 候選字換頁 |
| `↑` / `↓` | 移動候選字游標 |
| `Backspace` | 刪除組字中的一個字元 |
| `Esc` | 清除組字 |
| `Ctrl+Z` / `Ctrl+Shift+Z` | 復原 / 重做上屏文字 |
| `F1` | 顯示或隱藏快速鍵說明 |
| `Ctrl+Q` | 離開 |

## 建置

需求：Qt 6（Base、Declarative）、`librime`、`qmake6`、C++17 編譯器；
守護程式另需 Go、`wayland-client`、`xkbcommon`、`xcb-imdkit`、`xkbcommon-x11`。

```sh
./bin/build     # qmake6 + make，產出 build/omarchy-rime-go
./bin/test      # Qt Test 單元測試（不需 Wayland/X11）
./bin/build-go  # 產出 build/omarchy-rime
./bin/test-go   # go vet + go test
```

## 安裝

```sh
./bin/install
```

有免密碼 `sudo` 時會用 `pkgbuild/PKGBUILD` 以 `makepkg -fsi` 安裝；
否則自動退回使用者安裝（`~/.local/bin`、`~/.local/share/applications`），
一樣會出現在應用程式啟動器。

## Quickshell

Omarchy v4 的列由 Quickshell 繪製，沒有 Waybar 的 `custom` 模組協定，整合分成兩層：

1. **內建鍵盤配置小工具**：Quickshell 透過 `org.fcitx.Fcitx5` /
   `org.fcitx.Fcitx.Controller1` 讀取輸入法狀態。守護程式直接提供同一個 D-Bus 介面，
   所以列上會顯示目前方案（例如「拼」、「倉」、「注」），`Super + I` 與
   `Super + Shift + I` 也會切換 Rime 方案，不需要修改 Omarchy 的 shell。
2. **Rime 組字小工具**：`configs/quickshell/org.omarchy.rime` 是標準的 Quickshell
   bar-widget 外掛，以 `FileView` 監看 `/dev/shm/omarchy-rime-go-bar.json`。
   這個小工具就是輸入法的候選字視窗：候選字固定顯示在列上，不使用游標旁的
   浮動視窗。行為跟著方案走：
   - 選字標籤用引擎回報的 `select_labels`——預設是 `1 2 3…`，方案設了
     `menu/alternative_select_keys` 時顯示那些鍵（如 `a s d f g`），
     每頁候選數用方案的 `menu/page_size`
   - 被選中的候選字（space 會上屏的那個）以主題強調色加**底線**標記，
     不用粗體；隨選字、換頁、方向鍵即時移動
   - 換頁指示 `‹目前頁/總頁數›` 只在有多頁時出現。`RimeMenu.num_candidates`
     其實是**目前頁**的候選數，不是全部候選數；引擎因此用
     `candidate_list_begin/next/end` 走訪完整候選清單來計算總頁數
   - 主控台「選項」可設定列上候選字的字體與字體大小；設定寫入
     `~/.config/omarchy-rime-go/bar.json`，小工具以 `FileView` 監看並立即套用
   - 滑鼠：**點擊候選字直接上屏**、**滾輪換頁**（向上滾下一頁、向下滾上一頁）、
     badge 的**右鍵**開啟主控台（左鍵不做事，避免誤開視窗）
   - 閒置時顯示「中」，ASCII 模式顯示「A」；守護程式不是目前的輸入法
     （例如 fcitx5 搶走席位）時整個隱藏

安裝到使用者的 shell：

```sh
omarchy-rime-quickshell     # 使用者安裝後的指令
# 或
./scripts/install-quickshell-widget.sh
```

小工具會安裝到 `~/.config/omarchy/plugins/org.omarchy.rime-<雜湊>/` 並自動
`omarchy plugin enable org.omarchy.rime`。外掛 id 固定是 `org.omarchy.rime`，
但目錄帶有 `BarWidget.qml` 的內容雜湊：Quickshell 以檔案 URL 快取已載入的元件
（這個 Qt 版本沒有 `Qt.clearComponentCache()`），覆寫同一個檔案不會讓新程式上列，
換 URL 才會。升級後重跑安裝腳本即可，不需要登出。狀態檔即使 Quickshell 沒執行也會持續更新。

狀態檔欄位：

| 欄位 | 說明 |
| --- | --- |
| `text` / `alt` / `tooltip` / `class` | 與舊 Waybar 契約相同，`class` 為 `idle` / `composing` / `ascii` / `error` |
| `preedit` | 目前組字字串 |
| `candidates` | 目前頁的候選字（數量依方案的 `menu/page_size`） |
| `selectLabels` | 每個候選字的選字標籤 |
| `highlight` | 目前頁被選中候選字的 0-based 索引 |
| `pageSize` / `page` / `lastPage` / `totalPages` | 每頁數量、目前頁（1-based）、是否最後頁、總頁數 |
| `schema` | 目前方案名稱 |
| `ascii` | ASCII 模式時為 `true` |

## Rime 資料

- 共用資料：`/usr/share/rime-data`（由 `librime-data` 套件提供）
- 主控台使用者資料：`~/.local/share/omarchy-rime-go/rime`（**設定的來源**）
- 守護程式使用者資料：`~/.local/share/omarchy-rime/rime`
- 兩個目錄分開是必要的：兩個 `librime` 行程不能共用同一份 Rime userdb
  （學習詞典有檔案鎖）。分工如下：
  - **設定檔**（`default.yaml`、`*.custom.yaml`、詞典、lua 等）以主控台目錄為來源。
    按下「重新部署」時，守護程式先把主控台目錄的設定檔同步到自己的目錄
    （`--from`），再重新部署。同步採「較新者勝」：直接改守護程式目錄也可以，
    較新的檔案不會被主控台的舊檔覆蓋；同步不會刪除任何檔案。
  - **狀態**（`*.userdb/` 學習詞典、`user.yaml`、`installation.yaml`、`sync/`、
    `build/`）屬於各自的目錄，永遠不同步。
- 守護程式目錄與 `fcitx5` 的 `~/.local/share/fcitx5/rime` 互不影響，可安全並存。
  守護程式同一時間只允許一個實例，避免 `librime` 爭用使用者詞典的鎖。

## 專案結構

```text
omarchy-rime-go/
├── cmd/omarchy-rime/          # Go 守護程式入口
├── internal/
│   ├── rime/                  # librime cgo 封裝
│   ├── backend/               # Wayland input-method-v2 與 X11 XIM 後端
│   ├── lock/                  # 單一實例鎖（flock）
│   ├── fcitx/                 # fcitx D-Bus controller（Quickshell 方案指示器）
│   ├── control/               # 主控台 → 守護程式的重新部署 D-Bus 介面
│   ├── configsync/            # 主控台 → 守護程式的設定檔同步
│   └── quickshell/            # Quickshell JSON 狀態
├── src/
│   ├── backend.{h,cpp}       # 狀態、按鍵流程、設定、Quickshell、部署
│   ├── rimeengine.{h,cpp}    # librime 封裝（session / key / commit）
│   ├── keymap.{h,cpp}        # Qt 按鍵 → X11 keysym（Rime 需要）
│   ├── textbuffer.{h,cpp}    # 上屏文字的復原 / 重做
│   ├── theme.{h,cpp}         # 跟隨 Omarchy 主題與 Hyprland 圓角
│   ├── translator.{h,cpp}    # 跟隨 Omarchy 語言的 JSON 目錄
│   ├── quickshell.{h,cpp}        # Quickshell JSON 契約與訊號
│   ├── sessioninfo.{h,cpp}   # Wayland / X11 / 桌面偵測
│   ├── Main.qml              # 主視窗與鍵盤處理
│   └── i18n/{en,zh-TW,zh-CN}.json
├── tests/                    # Qt Test
├── pkgbuild/                 # PKGBUILD、.desktop、icon、systemd unit
├── scripts/                  # takeover / restore / Quickshell 小工具安裝
├── configs/quickshell/org.omarchy.rime  # Quickshell bar widget
├── bin/{build,test,build-go,test-go,install}
└── docs/
```

## 授權

MIT，見 [LICENSE](LICENSE)。應用程式外殼、主題 watcher 與 translator 依照
Omarchy 官方 app 範本（Omacut / Monologue，MIT，David Heinemeier Hansson）實作。
