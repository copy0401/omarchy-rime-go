# omarchy-rime-go

**RIME 輸入法主控台**，為 Omarchy（Hyprland + Quickshell）而寫的 Qt 6 / QML 桌面應用。
它直接連結 `librime`，在同一個視窗裡管理 Rime 方案選擇、重新部署，以及列上候選視窗、
字體與內聯顯示等設定，並把設定發布給 Quickshell。介面跟隨 Omarchy 主題與語言即時切換。

同 repo 內另有 `omarchy-rime` 守護程式（Go + cgo）：它是真正的全域輸入法，
以 Wayland `input-method-v2` 與 X11 XIM 兩個後端取代 `fcitx5`。

![RIME 輸入法主控台（淺色）](docs/screenshot-light.png)

![RIME 輸入法主控台（深色）](docs/screenshot-dark.png)

> **目前的定位**：Qt 主控台是 Rime 的方案與列上設定介面（方案切換、重新部署、候選視窗／字體設定）；
> `omarchy-rime` 守護程式則負責全域焦點與實際輸入，兩者共用同一套 Rime 引擎封裝與 Quickshell 契約。
> 全域輸入已可由 `omarchy-rime` 接管（Wayland 與 X11／Xwayland 皆已實測），
> `scripts/takeover.sh` 可停用 `fcitx5` 並切換環境變數。

## Omarchy 選單整合

安裝後，在 **設定 → 鍵盤** 會出現兩個新選項：

| 選項 | 說明 | 指令 |
| --- | --- | --- |
| **輸入法設定** | 開啟 RIME 主控台（方案切換、字型、候選視窗等） | `omarchy-rime-go` |
| **重新部署 RIME** | 把主控台的設定同步到守護程式並重新部署 | `omarchy-rime --redeploy --from ~/.config/omarchy-rime-go/rime` |

這兩個選項透過 `~/.config/omarchy/extensions/omarchy-menu.jsonc` 自動加入選單，
安裝腳本 `./bin/install` 會同步寫入。

## 功能

- **方案切換與部署**：內嵌 `librime`，列出 `rime-data` 中可用的方案，記住上次選擇；可重建使用者詞典。
- **列上候選視窗與字體設定**：候選視窗位置（列上／固定底部／固定頂部／跟隨游標／跟隨文字游標／不顯示）、列上字體與字級、內聯顯示樣式與列上即時開關。
- **跟隨 Omarchy**：深／淺色模式、強調色、圓角、語言（`zh-TW` / `zh-CN` / `en`）即時跟隨，無需重啟。
- **Quickshell 整合**：以 JSON 發布 `text`、`alt`、`tooltip`、`class`（`idle` / `composing` / `ascii` / `error`）與 `preedit`、`candidates`、`schema`；Quickshell 以 `FileView` 監看狀態檔。
- **工作階段診斷**：顯示 Wayland / X11、桌面名稱、`fcitx5`、Quickshell 與 Rime 守護程式是否執行。
- **快速關閉**：`Ctrl+Q` 離開主控台。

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
- 密碼與 PIN 欄位（`hidden_text` hint 或 password／pin purpose）不組字：按鍵原樣
  送給欄位，不顯示 preedit，也不會把組字內容上屏。離開該欄位後自動恢復。
- 客戶端回報游標前後文字被外部改變（`text_change_cause = other`）時，丟棄目前的組字，
  不會把前一個欄位的組字殘留到新欄位。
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
./scripts/takeover.sh      # 停用 fcitx5、啟用 omarchy-rime.service、寫入 environment.d
./scripts/restore-fcitx5.sh  # 只解除接管，恢復 fcitx5
./scripts/uninstall.sh     # 完整移除並恢復 fcitx5（見下方「移除」）
```

使用者安裝（`./bin/install`）之後，同樣的腳本會安裝為
`~/.local/bin/omarchy-rime-takeover`、`~/.local/bin/omarchy-rime-restore-fcitx5`
與 `~/.local/bin/omarchy-rime-uninstall`，腳本會自行找到 `~/.local/bin/omarchy-rime`。
接管時也會一併安裝 Quickshell 列上的 Rime 小工具（`omarchy-rime-quickshell`，
可單獨執行）。

`takeover.sh` 寫入 `~/.config/environment.d/90-omarchy-rime.conf`：

| 變數 | 值 | 原因 |
| --- | --- | --- |
| `XMODIFIERS` | `@im=omarchy-rime` | X11 / Xwayland 程式連到我們的 XIM 伺服器 |
| `QT_IM_MODULE` | （清空） | Omarchy 原本指向 `fcitx`，清空後 Qt 才會改用 Wayland text input |
| `SDL_IM_MODULE` | （清空） | 同上 |
| `GTK_IM_MODULE` | 不設定 | 設定成 `xim` 會讓 GTK3 在 Wayland 上失去輸入法；GTK3 會自行選擇 |

Wayland 端不需要任何環境變數，重新登入後即可完全生效。

## 移除

完整移除 `omarchy-rime-go`，並把桌面輸入法交還給 Omarchy 內建的 `fcitx5`：

```sh
# 系統套件安裝（/usr）：
sudo omarchy-rime-uninstall
# 使用者安裝（~/.local）：
omarchy-rime-uninstall
# 或從 repo 直接跑（自動偵測系統／使用者安裝位置）：
./scripts/uninstall.sh
```

> 若小工具是從外掛市集安裝的（只有 widget、沒有守護程式），也可以只移除小工具：
> `omarchy plugin remove copy0401.rime-go`。

`uninstall.sh` 依序執行，**保證移除後 `fcitx5` 與 `omarchy xcompose` 恢復正常**：

1. **恢復 fcitx5**：停用並移除 `omarchy-rime.service`（釋放 Wayland 輸入法席位）、
   unmask `omarchy-fcitx5.service`、移除 XDG autostart 的 `Hidden=true` 覆寫，
   並重新啟用 `omarchy-fcitx5.service`。
2. **還原輸入法環境變數**：刪除 `takeover.sh` 寫入的
   `~/.config/environment.d/90-omarchy-rime.conf`。Omarchy 自己的 fcitx5
   環境變數（`XMODIFIERS`、`QT_IM_MODULE` 等）隨即生效，
   `omarchy restart xcompose` 因此回到「重啟 fcitx5 套用 `~/.XCompose`」的正常行為
   （接管時 fcitx5 unit 被 mask，該命令最後一步會失敗；unmask 後即恢復）。
3. **移除 Quickshell 小工具**：`omarchy plugin disable copy0401.rime-go` 並刪除
   `~/.config/omarchy/plugins/copy0401.rime-go-*`。
4. **刪除二進位、啟動器入口、icon、systemd unit**（視安裝位置在 `/usr` 或 `~/.local`）。

預設**保留**你的設定與 Rime 學習詞典（`~/.config/omarchy-rime-go`、
`~/.local/share/omarchy-rime-go`、`~/.local/share/omarchy-rime`），以便重新安裝時
沿用；要一併清除請加 `--purge`：

```sh
omarchy-rime-uninstall --purge
```

> **恢復後確認**：登出／重新登入後執行
> `systemctl --user status omarchy-fcitx5.service`（應為 active），再
> `omarchy restart xcompose` 套用你的 `~/.XCompose`。列上的輸入法指示器會
> 再次顯示 fcitx5 的方案，`Super + I` 切換由 fcitx5 處理。
> 若只想暫時交還 fcitx5（還保留 omarchy-rime）、日後再接管，用
> `restore-fcitx5.sh` 而非 `uninstall.sh`。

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
| `Ctrl+Q` | 離開主控台 |

## 建置

**執行／運行依賴**（與 `pkgbuild/PKGBUILD` 的 `depends` 一致）：

| 套件 | 用途 |
| --- | --- |
| `qt6-base`、`qt6-declarative`、`qt6-wayland` | Qt 6 主控台（Base、QML/Quick、Wayland） |
| `librime`、`librime-data` | Rime 引擎與共用詞典資料 |
| `wayland`、`libxcb`、`libxkbcommon`、`xcb-imdkit`、`xcb-util`、`xkeyboard-config` | 守護程式的 Wayland 與 X11/XIM 後端 |
| `cairo`、`pango` | 守護程式在 Wayland 原生繪製跟隨文字游標的候選卡（文字排版與 shm 緩衝區） |

**建置依賴**（`makedepends`）：`gcc`、`make`、`go`、`wayland-protocols`（產生 Wayland 協定）、`qmake6`。

```sh
./bin/build     # qmake6 + make，產出 build/omarchy-rime-go
./bin/test      # Qt Test 單元測試（不需 Wayland/X11）
./bin/build-go  # 產出 build/omarchy-rime
./bin/test-go   # go vet + go test
```

## 安裝

這個 repo 同時提供兩種東西：

| 元件 | 說明 |
| --- | --- |
| **`omarchy-rime` 守護程式** | 真正的全域輸入法（取代 `fcitx5`），負責所有程式的焦點與上屏 |
| **Quickshell 列上小工具** | 把組字與候選字顯示在 Omarchy 的列上（外掛 id `copy0401.rime-go`） |

外掛市集（`plugins.omarchy.org`）**只會安裝列上小工具，不會安裝 `omarchy-rime` 守護程式**。
只有小工具、沒有守護程式時，狀態檔不會被寫入，小工具會保持隱藏，等於沒有輸入法。
要完整使用，請照下面「完整安裝」的順序做。

### 完整安裝：守護程式 + 列上小工具（建議）

依序執行，**順序不能顛倒**：

```sh
# 0. 取得原始碼
git clone https://github.com/copy0401/omarchy-rime-go
cd omarchy-rime-go

# 1. 建置並安裝二進位與小工具檔案
#    產出 omarchy-rime（守護程式）、omarchy-rime-go（主控台）與輔助腳本
./bin/install

# 2. 接管輸入法
#    停用 fcitx5、安裝並啟用 omarchy-rime.service、寫入 environment.d，
#    並把列上小工具安裝到 ~/.config/omarchy/plugins 後啟用
omarchy-rime-takeover

# 3. 登出再重新登入
#    environment.d 的 X11 變數只對新啟動的程式生效
```

`./bin/install` 有免密碼 `sudo` 時會用 `pkgbuild/PKGBUILD` 以 `makepkg -fsi` 安裝到
`/usr`；否則自動退回使用者安裝（`~/.local/bin`、`~/.local/share/applications`），
一樣會出現在應用程式啟動器。兩種情況下指令名稱都相同：

| 指令 | 作用 |
| --- | --- |
| `omarchy-rime-go` | 開啟 Qt 主控台（方案與設定） |
| `omarchy-rime-takeover` | 接管：停 fcitx5、啟用守護程式、安裝列上小工具 |
| `omarchy-rime-quickshell` | 只（重新）安裝／更新列上小工具 |
| `omarchy-rime-restore-fcitx5` | 只解除接管，交還 fcitx5 |
| `omarchy-rime-uninstall` | 完整移除（見「移除」） |

> 不經 `./bin/install`、直接從 repo 執行也可以：
> `./scripts/takeover.sh`、`./scripts/install-quickshell-widget.sh`、`./scripts/uninstall.sh`。

### 只用外掛市集安裝列上小工具

守護程式已由其他方式安裝並執行（例如只跑了 `./bin/install`，再由 systemd 啟動守護程式）時，
可以用外掛市集單獨安裝或更新列上小工具：

```sh
omarchy plugin add https://github.com/copy0401/omarchy-rime-go --enable
```

這會把整個 repo clone 到 `~/.config/omarchy/plugins/copy0401.rime-go/`，只載入 manifest
指到的 `configs/quickshell/copy0401.rime-go/BarWidget.qml`。

⚠️ **它不會安裝 `omarchy-rime` 守護程式。** 若還沒安裝守護程式，請先完成上面
「完整安裝」的第 1、2 步。另外，小工具的 id 固定是 `copy0401.rime-go`，
**同一時間只能有一種安裝來源**：

- 由 `omarchy-rime-takeover` / `omarchy-rime-quickshell` 安裝 → 目錄 `copy0401.rime-go-<雜湊>/`
- 由 `omarchy plugin add` 安裝 → 目錄 `copy0401.rime-go/`

兩者都用會讓外掛註冊表看到兩個同 id 的 manifest。選一種即可；「完整安裝」已經包含
小工具，不需要再從市集安裝一次。

## 使用

主控台是 Rime 的**方案與設定介面**，守護程式是**真正的全域輸入法**。兩者共用同一
Rime 引擎與 Quickshell 契約。

**開啟主控台**（切換方案、重新部署、調整候選視窗／列上字體／內聯樣式）：

```sh
omarchy-rime-go            # 命令列直接執行
# 或從應用程式啟動器（Super + Space）搜尋「RIME Console」
```

主控台只保留方案列與設定列；輸入與候選字由全域輸入法守護程式及列上小工具呈現。

**使用全域輸入法**（取代 fcitx5，負責所有程式的焦點）：

```sh
omarchy-rime-takeover      # 接管：停 fcitx5、啟用守護程式、寫 environment.d
# 登出／重新登入後生效；列上出現 Rime 指示器與候選字小工具
omarchy-rime-restore-fcitx5   # 只解除接管，交還 fcitx5
omarchy-rime-uninstall        # 完整移除並恢復 fcitx5（見「移除」）
```

全域輸入法的所有操作跟 Omarchy 原生的 fcitx5 一致：`Ctrl+Space` 中英切換、
列上小工具顯示「中／A」與候選字、`Super + I`／`Super + Shift + I` 切換方案、
badge 右鍵開啟主控台、點候選字上屏、滾輪換頁。詳見下方「鍵盤操作」與「Quickshell」。

## Quickshell

Omarchy v4 的列由 Quickshell 繪製，沒有 Waybar 的 `custom` 模組協定，整合分成兩層：

1. **內建鍵盤配置小工具**：Quickshell 透過 `org.fcitx.Fcitx5` /
   `org.fcitx.Fcitx.Controller1` 讀取輸入法狀態。守護程式直接提供同一個 D-Bus 介面，
   所以列上會顯示目前方案（例如「拼」、「倉」、「注」），`Super + I` 與
   `Super + Shift + I` 也會切換 Rime 方案，不需要修改 Omarchy 的 shell。
2. **Rime 組字小工具**：`configs/quickshell/copy0401.rime-go` 是標準的 Quickshell
   bar-widget 外掛，以 `FileView` 監看 `/dev/shm/omarchy-rime-go-bar.json`。
   這個小工具就是輸入法的候選字視窗，有六種顯示模式（主控台「候選視窗」六選一，寫入 ~/.config/omarchy-rime-go/bar.json 的 candidateWindow）：
    - bar（預設）：候選字與頁碼固定在列上，緊貼中／英按鈕（原始行為）
    - docked：組字時在**屏幕下方中央**浮出固定候選窗，組字結束自動隱藏；窗內點候選可上屏、滾輪換頁
    - top：組字時在**屏幕頂部中央**浮出固定候選窗，其餘行為同 docked
    - floating：候選窗**跟隨游標**（每 100 ms 輪詢 `hyprctl cursorpos`；Quickshell
      0.3.2 不轉發 cursorMove rawEvent，故無法事件驅動），多螢幕時跟隨游標所在螢幕；
      組字結束自動隱藏
    - caret：候選窗**跟隨文字游標**。Wayland 後端在 input-method popup surface 上由
      守護程式原生繪製候選卡（cairo + Pango，主題顏色、圓角、字型與列上小工具一致，
      支援高 DPI 分數縮放、點擊候選上屏與滾輪換頁），Hyprland 會將它定位在文字游標旁，
      小工具本身不渲染。X11/XIM 後端從 preedit 的 `XNSpotLocation`（spot location）取得
      文字游標位置並換算成根座標，透過狀態檔 `caret*` 欄位交給列上小工具，在游標下方
      顯示同一張候選卡（點擊候選上屏、滾輪換頁、多螢幕依游標所在螢幕定位）；客戶端
      未回報 spot location 時退回 **docked** 固定候選窗（不會假裝跟隨滑鼠）。
    - none：候選視窗均不顯示，只保留列上的中／英按鈕
    中／英按鈕永遠留在列上。行為跟著方案走：
   - 選字標籤用引擎回報的 `select_labels`——預設是 `1 2 3…`，方案設了
     `menu/alternative_select_keys` 時顯示那些鍵（如 `a s d f g`），
     每頁候選數用方案的 `menu/page_size`
   - 被選中的候選字（space 會上屏的那個）以主題強調色加**底線**標記，
     不用粗體；隨選字、換頁、方向鍵即時移動
   - 換頁指示 `‹目前頁/總頁數›` 只在有多頁時出現。`RimeMenu.num_candidates`
     其實是**目前頁**的候選數，不是全部候選數；引擎因此用
     `candidate_list_begin/next/end` 走訪完整候選清單來計算總頁數
   - 主控台設定列可設定列上候選字的字體與字體大小（6–72；預設跟隨 Omarchy 系統文字大小，
     即 `~/.config/omarchy/shell.toml` 的 `[font] base-size`）；設定寫入
     `~/.config/omarchy-rime-go/bar.json`，小工具以 `FileView` 監看並立即套用
   - 滑鼠：**點擊候選字直接上屏**、**滾輪換頁**（向上滾下一頁、向下滾上一頁）、
     badge 的**右鍵**開啟主控台（左鍵不做事，避免誤開視窗）
   - 閒置時顯示「中」，ASCII 模式顯示「A」；守護程式不是目前的輸入法
     （例如 fcitx5 搶走席位）時整個隱藏

安裝到使用者的 shell（**三選一，不要混用**）：

```sh
omarchy-rime-quickshell                        # 使用者安裝後的指令
./scripts/install-quickshell-widget.sh         # 直接從 repo
omarchy plugin add https://github.com/copy0401/omarchy-rime-go --enable  # 外掛市集
```

前兩者（`takeover.sh` 會自動呼叫）安裝到 `~/.config/omarchy/plugins/copy0401.rime-go-<雜湊>/`；
外掛市集 clone 到 `~/.config/omarchy/plugins/copy0401.rime-go/`。三者的 manifest id 都是
`copy0401.rime-go`，**只選一種**，否則外掛註冊表會看到重複 id。

安裝腳本會自動 `omarchy plugin enable copy0401.rime-go`。目錄帶有 `BarWidget.qml`
的內容雜湊：Quickshell 以檔案 URL 快取已載入的元件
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
| `backend` | 目前處理聚焦客戶端的後端：`wayland` 或 `x11`（小工具據此選擇 Wayland 原生 caret 或 X11 小工具 caret） |
| `caret` / `caretX` / `caretY` / `caretW` / `caretH` | X11/XIM 聚焦輸入框的文字游標矩形（根座標）；小工具在 `caret` 模式據此定位候選卡，Wayland 不填 |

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
├── configs/quickshell/copy0401.rime-go  # Quickshell bar widget
├── bin/{build,test,build-go,test-go,install}
└── docs/
```

## 常見問題

### 輸入法沒反應／按鍵進不了欄位
最常見是**還沒登出重登**。`takeover.sh` 寫的 `environment.d` 變數只對
**新啟動**的程式生效，現有 session 的程式仍連著舊輸入法。登出再登入（或重啟
Hyprland session）後才完整接管。Wayland 程式不需要變數，但 X11／Xwayland 程式
（GTK3、SDL 等）要靠 `XMODIFIERS`，只有新 session 才有。

### 切換方案後列上指示器沒更新
列上指示器透過 fcitx D-Bus 讀狀態。確認 `omarchy-rime.service` 正在執行且
已取得輸入法席位：`systemctl --user status omarchy-rime.service`。若 fcitx5
還活著並佔住席位，指示器會顯示 fcitx5 的舊狀態——先確認 `takeover.sh` 已執行、
fcitx5 已被 mask（`systemctl --user list-units | grep fcitx5`）。

### 守護程式啟動失敗：使用者詞典被鎖
兩個 `librime` 行程不能共用同一份 userdb。若同時開了主控台與守護程式且用了
同一個使用者目錄，會報 `resource temporarily unavailable`／LOCK 錯誤。
主控台（`~/.local/share/omarchy-rime-go/rime`）與守護程式
（`~/.local/share/omarchy-rime/rime`）**必須分開**。也確認沒有第二個守護程式實例
（單一實例鎖會拒絕）。

### 主控台啟動即退出、無視窗
通常是 QML 載入失敗。用
`QT_QPA_PLATFORM=offscreen ./build/omarchy-rime-go` 看輸出，或查
`journalctl --user -u ...`。常見原因：Qt 版本太舊不支援某個屬性（例如
`clearButtonEnabled` 需要 Qt 6.14+）、`resources.qrc` 少了某個 `.qml`／`.json`。
修改 QML 後務必實際啟動，不能只看編譯成功。

### 按 Ctrl+Space 切不進 ASCII ／切不回中文
兩個後端的 ASCII 狀態共用同一個 Rime session，一律從引擎讀
`Engine.ToggleASCII()`，不要各自快取。若 ASCII 模式殘留內聯文字，是後端
`applyContext` 未在 composition 清空時清除內聯——更新到含內聯修正的版本。

### `omarchy restart xcompose` 失敗
接管期間 fcitx5 unit 被 mask，Omarchy 的該命令最後一步 `start fcitx5` 會失敗。
改用 `omarchy-rime-restart-xcompose`（會自動重啟目前真正在管的輸入法）。
移除（`uninstall.sh`）後 fcitx5 恢復，`omarchy restart xcompose` 回到正常。

### 移除後 fcitx5 還是沒接管
`uninstall.sh` 會停用 `omarchy-rime.service` 並 unmask fcitx5。若還是沒有，
手動確認：`systemctl --user is-active omarchy-fcitx5.service`，以及
`~/.config/environment.d/90-omarchy-rime.conf` 已刪除。fcitx5 的 unit 是
`Restart=always`，unmask 後應自動回來；最後一步仍是登出重登。

## 授權

MIT，見 [LICENSE](LICENSE)。應用程式外殼、主題 watcher 與 translator 依照
Omarchy 官方 app 範本（Omacut / Monologue，MIT，David Heinemeier Hansson）實作。
