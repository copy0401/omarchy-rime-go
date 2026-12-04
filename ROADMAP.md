# omarchy-rime-go 實作進度與規劃

最後更新：2026-12-04

## 目標

以 `omarchy-rime` 取代 fcitx5，成為 Omarchy／Hyprland 的全域 Rime 輸入法。
候選字固定顯示在 Quickshell 列上，不顯示游標旁的浮動候選視窗；Qt 主控台負責
方案、部署與列上外觀設定。

## 已完成

### Rime 引擎與主控台
- [x] Qt 6／QML 主控台：真實 librime 組字、候選、選字、上屏、方案切換。
- [x] 主題與語言跟隨 Omarchy（`en`、`zh-TW`、`zh-CN`）。
- [x] Go cgo `internal/rime` 封裝，含 session 重建、ASCII 模式、選字標籤。
- [x] 17 個 Qt 測試與 Go 各套件測試。
- [x] `scripts/check-qml.sh`：build 前阻擋 QML syntax error，避免產生無法開啟的主控台。

### 全域輸入
- [x] Wayland `input-method-v2` + virtual keyboard。
- [x] X11 XIM（GTK3 preedit、feedback、caret、上屏）。
- [x] 未消耗按鍵轉發、Ctrl+Space 切換並清除組字。
- [x] ~~長按 Backspace 重複~~（已停用）：合成 repeat 在 commit 前後仍發鍵，
      剛輸入的字馬上被刪；`set_repeat_consumed` 一律傳 0，長按一次只刪一碼，
      C 層機制保留待日後以 flag 恢復。
- [x] 單一實例鎖、席位被搶時退避重試與錯誤狀態。
- [x] fcitx 相容 D-Bus controller，Omarchy 原生鍵盤小工具與 Super+I 可用。
- [x] `takeover.sh`／`restore-fcitx5.sh`，處理 fcitx5 自動重啟與 XDG autostart。

### Quickshell 與設定同步
- [x] 候選字固定顯示於列上；主題強調色＋底線，不加粗，不顯示 preedit。
- [x] 方案選字標籤、`menu/page_size`、點擊上屏、滾輪換頁、右鍵開主控台。
- [x] 總頁數修正：以 candidate-list iterator 計算完整候選數，顯示 `‹目前頁/總頁數›`。
- [x] 主控台重新部署跨行程同步到 daemon，方案清單立即更新。
- [x] 列上字體與字體大小設定檔（`~/.config/omarchy-rime-go/bar.json`）。
- [x] `--no-inline` 選項：preedit 不經 Wayland 內聯顯示（省掉 input-method 往返延遲），
      改由列上小工具直接顯示組字；daemon 以 `inline:false` 通知列上。
- [x] 列上小工具只顯示中／英狀態與候選字，不再顯示組字碼（preedit）。
- [x] 字體設定修復：`barSettings` 原為 `readonly`，`readSettings()` 無法改寫，
      字體 family／size 一直沒生效；改為一般 `property var` 後正常。
- [x] `omarchy-rime-restart-xcompose`：接管後取代 `omarchy restart xcompose`
      （該指令最後一步 start fcitx5 會因 unit 被 mask 而失敗），改為重啟 omarchy-rime。

## 目前優先處理

### P0：輸入正確性與穩定性
- [x] **選字後多一碼**：select key 選中候選後 librime 不上屏，下一碼黏在選中文本後
      （inline 顯示「人啊ㄖ」）。`Engine.ProcessKey` 現在偵測「候選清空＋preedit 非空」
      自動上屏：選字即上屏，下一碼開新組字（真引擎測試鎖定）。
- [x] **內聯顯示恢復**：移除 --no-inline drop-in，daemon 回到預設（inline on），
      聚焦客戶端的文字框即時顯示組字輸入碼（注音符號形式）。`--no-inline` flag
      保留可再關。
- [x] **注音選字鍵 Shift+A**：`alternative_select_keys: ABCDEFGHIJ` 只匹配大寫
      keysym。daemon 的 Wayland/X11 後端本來就原樣傳 'A'+Shift（正確），但主控台
      `keymap.cpp` 把 Shift+A 降級成 'a'+Shift，注音下變成輸入 ㄇ。已對齊 daemon
      行為（真引擎探針驗證：'A' 選中第一候選、'a'+Shift 輸入 ㄇ），刪除死代碼
      `NormalizeKeysym` 並在 AGENTS.md 記錄約定。
- [ ] **修飾鍵卡住**：已加入 grab release 時的按鍵 release 與 modifiers 歸零；
      仍需使用者在真實桌面反覆測試 Ctrl+Space、按住 Ctrl 切換視窗、切換後快捷鍵。
- [x] 被 Rime 消耗的多個按鍵，release 追蹤已是集合（`swallowedKeys` 為 map）。
      進一步修復 X11 後端改用**硬體 keycode** 配對：原先用 keysym，會隨 Shift 等修飾鍵
      變化（Shift+a 先鬆 Shift，release 的 keysym 變 `a`），組合鍵後多餘的 release
      會被轉發給客戶端。Wayland 後端本來就用 keycode。
- [x] **Super 組合鍵被 Rime 吞掉**：librime 的 `KeyEvent::super()` 用 `kSuperMask`
      （1<<26），不是 X 的 Mod4（1<<6）；不換位時 Super+C/V 等會被 speller 當普通
      字母組字，客戶端收不到。`internal/rime` 新增 `translateXMask()` 在
      `ProcessKey` 換位，Ctrl/Shift/Alt 位序與 librime 一致可直傳
      （已對照 librime key_table.h/cc 源碼）。`MaskRelease` 同步修正為 1<<30。
      測試：mask 位序、換位函式、真引擎組合鍵轉發。
- [ ] 已知小限制（記錄備查）：X11 的 Ctrl+Space toggle 無 repeat 防抖，按住不放
      會因 X server 的 auto-repeat 重複觸發中英切換；Wayland 端用
      `set_repeat_consumed(0)` 已避免。
- [ ] 每次變更後跑 `./bin/build`、`./bin/test`、`./bin/test-go`，並做一輪真實
      Wayland／X11 輸入 smoke test；測試結束關閉測試視窗。

### P1：主控台 UI（單頁精簡版）
- [x] 主控台改為單一頁面、單行測試輸入欄位：上方方案＋中英狀態＋重新部署＋資料夾按鈕，
      中段單行輸入＋候選列＋上屏輸出，底部列上字體設定；移除 4 分頁與側欄。
- [x] QML 載入失敗根因修復：`Component { id: 大寫 }` 5 處（Qt 6 ID 不能大寫開頭）、
      11 處 `Frame { radius: }`、badge `Rectangle { padding: }`、
      delegate `containsMouse` 錯放，全部修正後主控台可開啟。
- [x] 字體下拉選單逐字豎排修復：`[""] + backend.fontFamilies` 在 QML 的 JS 裡是
      字串相加，模型變成 21365 個單字元項（"Adwaita Sans" 顯示成 a/d/w/a/i/t/a）；
      改用 `[""].concat(backend.fontFamilies)` 後為 886 個完整字體條目。
      空字串佔位項加自訂 delegate 顯示「主題字體（自動）」。
- [x] 字體設定端到端確認：主控台 SpinBox → `bar.json`（22）→ widget 熱載入即時變化
      （直接改 bar.json 為 34，列上「中」徽章立即放大，讀取路徑生效）。

### P2：發佈品質
- [ ] 統一版本號（`PKGBUILD`、主控台關於資訊、README）並更新套件版本。
- [ ] 驗證重新登入後 environment.d、Wayland、X11、Quickshell 全部自動生效。
- [ ] 以 `pactree`／`pacman -Qi` 檢查 Omarchy 套件對 fcitx5 的依賴，再決定是否提供移除指引。
- [ ] 更新 AGENTS.md 的已知協定細節與手動驗證清單。

### P3：後續改善
- [ ] 更完整的整合測試（自動啟動臨時 Wayland client、驗證 commit 與 modifier 狀態）。

## 方案與前端研究（2026-12-04）

### 熱鍵機制（librime 1.17 源碼核實）
- 刪詞 = Editor 的 `delete_candidate` action（`ctx->DeleteCurrentSelection()`），
  只對**用戶詞典已學習的詞**有效；系統詞無動作。
- 注音的 `fluency_editor` 是 **FluidEditor 別名**，默認綁定 **Ctrl+Delete** 刪詞；
  **沒有 Shift+Delete 綁定**。`default.yaml` 的 emacs_editing 把 Ctrl+K 重映射成
  Shift+Delete，但該重映射依賴 default 層配置進 schema config。
- 修法（已部署）：`bopomofo_tw.custom.yaml`（console/daemon 兩個用戶目錄）patch
  `editor/bindings/+` 加 `Shift+Delete: delete_candidate`，並把 `Control+k →
  Shift+Delete` 重映射寫進 `key_binder/bindings/+`（不依賴 default 合併）。
  三個熱鍵全通：Ctrl+Delete、Shift+Delete、Ctrl+K。
- librime API 亦有 `delete_candidate_on_current_page`（可做 bar 右鍵刪詞）。

### rime-bopomofo（官方注音方案）
- 本機 v1.8（Arch 包 20251223）：**大寫字母鍵**選詞（alternative_select_keys
  ABCDEFGHIJ）、上下鍵＋回車。
- 官方 master v3.1：改 **Shift+數字**選字（alternative_select_labels ⇧1..⇧0，
  key_binder 把 Shift+符號重映射為 KP_1..KP_0），**八股文** grammar 整句輸入，
  依賴 terra_pinyin 詞典與 librime>=1.16（本機 1.17 ✓）。
- 兩版都有的功能面：四字形開關（漢/简/港/臺）、反查（`筆畫）、Ctrl+Shift+4 簡繁
  切換（v3.1）、custom_phrase 自定義短語。

### ibus-rime（參考前端）
- 設置存於 **config 命名空間 `ibus_rime`**（`rime_api->config_open`）——我們可用
  `omarchy_rime` 命名空間存 daemon 設置，隨方案配置分發。
- 內聯顯示三態對照：`inline_preedit`（開/關）、**`preedit_style: composition`
  （顯示原始輸入碼）| `preview`（顯示轉換預覽）**、`cursor_type`（insert|select）。
  Rime API 對應 `composition.preedit` 與 `commit_text_preview`（後者已在我們的
  getContext 取得）。
- 狀態以 property 暴露給面板——我們已用 fcitx D-Bus controller 實現同等能力。

### 後續開發項目（依優先級）
1. [x] **內聯顯示模式**（對齊 ibus-rime）：off / composition（輸入碼）/ preview
   （轉換預覽）。後端以 `inlineMode` 三態渲染（preview 用 `commit_text_preview`），
   D-Bus `Get/SetInlineMode` + `--set-inline` CLI，持久化到
   `~/.config/omarchy-rime-go/config.json`，主控台底部以下拉選單切換。
2. **刪詞熱鍵用戶驗收**：打幾個字讓詞典學習後，實測 Ctrl+K / Shift+Delete /
   Ctrl+Delete（只刪自造詞）。
3. **主控台熱鍵說明**：列出刪詞、簡繁、反查等可用熱鍵。
4. **方案升級評估**：bopomofo_tw v1.8 → 官方 v3.1（Shift+數字選字、八股文整句、
   反查）；部署官方 rime-bopomofo + terra_pinyin 到用戶目錄，需說明選字習慣改變。
5. **bar 候選右鍵刪詞**：`delete_candidate_on_current_page` API。
6. **custom_phrase 管理**：主控台編輯自定義短語（user_dict）＋重新部署。
7. **用戶詞典查看／清理**（主控台）；**status_hint**（光標處顯示中英）；**合成
   repeat 以 flag 恢復**。
- [ ] X11 與 Wayland 的按鍵／修飾鍵行為共用測試案例。
- [ ] 視實際需求增加列上外觀選項，但不引入浮動候選視窗。

## 下次工作順序

1. 實測並收尾修飾鍵卡住問題（真實桌面反覆測 Ctrl+Space、按住 Ctrl 切窗）。
2. 登出重新登入，驗證 environment.d、Wayland、X11、Quickshell 全部自動生效。
3. 清理 `--no-inline` 遺跡：state.go 的 `Inline` 欄位已無讀取者，可移除；
   或未來若要「列上顯示組字碼」選項時再復用。
4. 以 pactree 檢查 fcitx5 依賴，評估移除指引；打 tag 發佈 0.3.1。
5. （低優先）X11 toggle shortcut 的 auto-repeat 防抖。
