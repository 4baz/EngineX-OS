<div align="center">

<img src="./docs/assets/hero-banner-zh-TW.svg" alt="EngineX OS 5.4.0.5" width="100%">

<br>

<a href="./README.md"><img src="https://img.shields.io/badge/English-30363d?style=for-the-badge" alt="English"></a>
<a href="./README.zh-CN.md"><img src="https://img.shields.io/badge/%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-30363d?style=for-the-badge" alt="简体中文"></a>
<a href="./README.zh-TW.md"><img src="https://img.shields.io/badge/%E7%B9%81%E9%AB%94%E4%B8%AD%E6%96%87-00e676?style=for-the-badge" alt="繁體中文"></a>

<br>

**[核心功能](#features)** · **[更新內容](#whats-new)** · **[下載與安裝](#install)** · **[讚賞支持](#sponsor)**

**官網與使用指南**：<https://enginexdj.com> · **Mod 社群**：<https://enginexdj.com/#mods>

</div>

<br>

**EngineX OS 5.4.0.5** 是基於官方 Engine OS 5.4.0 的開源客製系統，支援 Denon DJ、Numark 與 Rane 共 16 款獨立設備。

| 世代 | 支援機型 | 安裝方式 |
| :--- | :--- | :--- |
| 一代機（8 款） | `SC5000` · `SC5000M` · `SC6000` · `SC6000M` · `PRIME 4` · `PRIME 2` · `PRIME GO` · `Mixstream Pro` | 隨身碟直刷（`*-Update.img`） |
| 二代 32 位元機（6 款） | `SC LIVE 4` · `SC LIVE 2` · `PRIME 4+` · `PRIME GO+` · `Mixstream Pro+` · `Mixstream Pro Go` | 首次解鎖，之後隨身碟或 Wi-Fi 升級 |
| 二代 64 位元機（2 款） | `PRIME 4 G2` · `Rane SYSTEM ONE` | 首次解鎖，之後隨身碟或 Wi-Fi 升級 |

---

<a id="features"></a>
<a id="gallery"></a>

## 核心功能

<table>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/01-deck-stems-official-pads.png" width="100%" alt="4 軌 Stems 分軌"><br>
<b>即時 4 軌 Stems 分軌</b><br>
<sub>任意曲目左滑即可拆出人聲、旋律、貝斯與鼓組，直接用打擊墊或 EQ 旋鈕控制。</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/03-sources-5-streaming-platforms.png" width="100%" alt="7 大串流與掃碼登入"><br>
<b>7 大串流與掃碼登入</b><br>
<sub>手機掃碼登入 TIDAL、網易雲、Spotify（比對播放）、Deezer、SoundCloud、Beatport 與 Apple Music，支援 WebDAV / NAS。</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/29-rekordbox-folder-stems.png" width="100%" alt="Rekordbox 隨身碟與連線"><br>
<b>Rekordbox 隨身碟與 Pro DJ Link</b><br>
<sub>插上 rekordbox 5/6/7 隨身碟秒開歌單、熱標與拍線，也能用網路線直接連線 CDJ-3000 與 XDJ-AZ。</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/12-4deck-shadow.png" width="100%" alt="四軌連線檢視"><br>
<b>連線雙軌與四軌檢視</b><br>
<sub>同螢幕檢視連線播放機的即時波形，內建 5 組自訂版面預設與介面縮放。</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/33-profile-playback-color-fx.png" width="100%" alt="先鋒風格 Color FX"><br>
<b>17 種先鋒風格 Color FX、載入曲目增益與音質保護</b><br>
<sub>17 種 Color FX 風格任選，支援全系 16 款機型載入曲目增益，並帶主輸出防破音與拔碟保護。</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/08-control-center.png" width="100%" alt="控制中心與四語切換"><br>
<b>控制中心與四語切換</b><br>
<sub>一鍵切換波形樣式與智慧同步，支援繁體中文、简体中文、English 與 Español 即時切換。</sub>
</td>
</tr>
<tr>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/14-webui-console.png" width="100%" alt="網頁主控台"><br>
<b>網頁主控台、Wi-Fi 傳歌與唯讀隨身碟</b><br>
<sub>瀏覽器裡 Wi-Fi 傳歌、直播推流、管理 Stems 與外掛，或開啟唯讀媒體保護借來的隨身碟不被寫入。</sub>
</td>
<td width="50%" align="center" valign="top">
<img src="./docs/assets/screenshots/zh-TW/06-preferences-enginex-github-update.png" width="100%" alt="螢幕一鍵更新"><br>
<b>螢幕一鍵線上更新</b><br>
<sub>播放機連網即可在 設定 → 關於 / 更新 一鍵升級至新版，無須連接電腦。</sub>
</td>
</tr>
</table>

<a id="benchmarks"></a>

| SC5000 實測對比 | 原廠 / 舊版 | `EngineX OS 5.4.0.5` |
| :--- | :--- | :--- |
| **Rekordbox 隨身碟開啟速度** | 首次約 8 分鐘，重插 15–24 秒 | **首次 `< 2 秒`**，**重插 `0.03 秒`** |
| **閒置記憶體（總 2 GB）** | 約 680–780 MB | **`1,042 MB` 可用** |
| **有線網路孔速度** | 100 Mbps | **`1 Gbps`** |

---

<a id="whats-new"></a>

## 5.4.0.5 更新內容

### 5.4.0.5

新功能與修復，並包含 5.4.0.4 r2 至 r5 的全部內容。已安裝 5.4.0.4 或更早版本的播放機在 `設定 → 關於 / 更新 → 更新` 即可升級；音樂、曲庫與設定都會保留。

<!-- NEW-IN-5.4.0.5: add one "- **...**: ..." line per new fix directly below this comment, in all three READMEs -->
- **DVS 在 PRIME 4 G2 與 SYSTEM ONE 上可以使用了**：PRIME 4 G2 可以用兩台唱盤，接 CH3 和 CH4；SYSTEM ONE 可以在 AUX 接一台。以前 DVS 在這兩款機型上聽的是麥克風輸入，所以一直用不了。尚未在實機上驗證。
- **PRIME 4 與 PRIME 4+ 在 CH3 上使用 DVS 的限制大幅減少**：為其他碟軌開關 DVS 時，正在跟隨唱片的碟軌會繼續播放；`自動增益` 可以保持開啟；**ZONE** 也能正常使用，開啟期間 DVS 只使用 CH4。Deck 4 以外的碟軌使用 DVS 時，各碟軌的音量仍低 6 dB。
- **DVS 只出現在真正能用的機型上**：PRIME GO、PRIME GO+、PRIME 2、SC LIVE 2 與 Mixstream 系列不再顯示這項設定。它們的軟體收不到單獨的唱盤訊號；在 PRIME GO、PRIME GO+ 與 PRIME 2 上，開啟 DVS 還會讓錄音和直播沒有聲音。我們以前說這些機型也能用，這是錯的。以前開啟過的設定會被忽略。
- **SC5000 與 SC6000 可以直接輸出 48 kHz**：`設定檔 → 播放 → 輸出重取樣器` 新增第三個選項 `48 kHz 直出`。Engine 內部以 48 kHz 工作，選它之後到輸出端不再做任何轉換。預設不開啟，切換會重新啟動 Engine。還沒有實體播放機執行過：如果沒有聲音、變慢或有雜音，請換回 `5.4 Sinc`。
- **EQ 旋鈕也能留下回聲**：`設定檔 → 播放 → 分軌 EQ 模式` 與 `分軌效果打擊墊` 都開啟時，把 EQ 旋鈕快速轉到底會拿掉對應的分軌，並像打擊墊一樣留下按拍重複的回聲：高頻對應人聲，中頻對應旋律與貝斯，低頻對應鼓組。慢慢轉到底則只是淡出，不留回聲；往回轉，分軌立即恢復（帶混音器的 32 位元機型）。
- **PRIME 4 G2 與 SYSTEM ONE 的分軌打擊墊也及時生效**：分軌從隨身碟或記憶卡載入較慢時，打擊墊已經變暗，對應的分軌卻還在響。其他機型已在 r5 修復。
- **可以關閉開機動畫**：網頁主控台 **碟機 → 曲庫、網路與系統 → 開機動畫**。關閉後播放機只顯示靜態開機畫面，Engine 準備好就直接進入。預設開啟，下次啟動起生效；點一下螢幕仍可跳過動畫。
- **SC LIVE 2 與 Mixstream 系列的直播推流**：有人對著麥克風說話時，聽眾只聽得到人聲，聽不到音樂。現在兩者都聽得到。
- **`始終唯讀` 下的 rekordbox 磁碟**：Hot Cue 備註可以儲存（儲存在播放機裡）；Mac（APFS）磁碟的曲目、Cue 與波形現在也能正常顯示。磁碟本身不會被寫入。
- **修復官方 Engine 的兩個小問題**：按備註排序的清單會給備註留出足夠的寬度；二代機上，設為某個隨身碟的 A / B / C 按鍵不再停在準備清單。
- **Wi-Fi 拖曳傳歌**：檔案還在上傳時關閉或重新啟動播放機，不會再在磁碟上留下隱藏的半個檔案。

來自 5.4.0.4 r2 至 r5 的內容：

- **資料夾開啟快得多**：在我們的測試中，632 首曲目的資料夾開機後第一次開啟只需 5 秒，官方版需要 56 秒。
- **切換隨身碟不再重新啟動**：在搜尋中用過篩選後，或資料夾開啟時拔出隨身碟，也不會再重新啟動。
- **rekordbox 隨身碟原樣可用**：波形、網格、Cue 與 Hot Cue 第一次載入就在，不再重新分析，連線播放機和寫保護的記憶卡也一樣。
- **Windows 上的 rekordbox 7.3 透過 Pro DJ Link 載入曲目**，不再提示「Track download failed」。
- **連線播放機的波形即時跟隨**，循環、刷碟與倒放時也一樣。連線播放機請一起升級。
- **DVS 跟隨唱片**：每張時間碼唱片都能認出，並自己找到輸入；PRIME 4 與 PRIME 4+ 可以用兩台唱盤。
- **串流曲目的分軌**：TIDAL（使用你自己的登入）、SoundCloud、Apple Music 與 Amazon Music，清單會顯示哪些曲目已有分軌。受保護的音訊串流不會被觸碰。
- **PX 效果恢復正常**：SC LIVE 4 上聽得到了，並跟隨 Beats、Feedback 與 Frequency 旋鈕。
- **Traktor 匯入**：讀取 Traktor 寫在 MP3 檔案裡的 Hot Cue、Loop、網格與調性（預設關閉，位於網頁主控台 **擴充**）。
- **新增（預設關閉）**：一體機的 `設定 → 混音器 → 輸出 EQ`，SC LIVE 4 / SC LIVE 2 的 `設定 → 麥克風 / Aux → 麥克風效果`，以及 32 位元機型的 `設定檔 → 播放 → 分軌效果打擊墊`。

### 5.4.0.4 r5

已安裝任何 5.4.0.4 版本的播放機在 `設定 → 關於 / 更新 → 更新` 即可升級；版本號仍顯示 5.4.0.4，音樂、曲庫與設定都會保留。

- **資料夾開啟快得多**：開機後第一次開啟資料夾可能要等將近一分鐘，官方版更久；在我們的測試中，632 首曲目從 33 秒縮短到 5 秒。
- **DVS 能認出每張時間碼唱片**，無論怎樣開始，換唱片後也一樣；r4 會把第一代 Traktor 唱片誤認成第二代，碟軌一直不動。
- **PRIME 4 / PRIME 4+ 的 DVS 可以用兩台唱盤，接到 CH3 和 CH4**；以前只有 CH4 能用。Deck 4 以外的碟軌開啟 DVS 時，各碟軌的音量低 6 dB。
- **Traktor 匯入能讀取真實檔案**：Traktor 寫入 MP3 的 Hot Cue、Loop 與網格會被匯入，不再被略過。
- **瀏覽介面停在原處**：已登入串流的第二代機型開機後，不會再自己跳走。
- **PRIME 4 / PRIME 4+**：把通道從 LINE 切回 USB 後，電平表最後亮著的燈不再一直亮著。
- **串流曲目會在清單裡顯示分軌**以及由誰產生，標題也正確；分軌載入較慢時，按下打擊墊後那一軌也會及時靜音（PRIME 4 G2 與 SYSTEM ONE 除外）。
- **用 Mac 做分軌電腦**：使用 python.org 的 Python 也能下載模型了。

### 5.4.0.4 r4

已安裝任何 5.4.0.4 版本的播放機在 `設定 → 關於 / 更新 → 更新` 即可升級；版本號仍顯示 5.4.0.4，音樂、曲庫與設定都會保留。連線播放機請一起升級。

- **切換隨身碟不再重新啟動**：自 5.4.0.3 r5 起，在搜尋中用過篩選後，或資料夾開啟時退出、拔出隨身碟，Engine 可能重新啟動。現已連同找到的同類問題一併修復；曲庫列表的運作方式與官方版完全一致。
- **rekordbox 隨身碟不再重新分析**：波形、網格、Cue 與 Loop 在第一次載入時就取自隨身碟，連線播放機和寫保護的記憶卡也一樣；可能讓隨身碟 Cue 遺失的問題已修復。
- **連線播放機的波形即時跟隨**，循環、刷碟與倒放時也一樣；曲目更快出現。
- **官方串流曲目的分軌**：TIDAL（使用你自己的登入）、SoundCloud、Apple Music 與 Amazon Music，任何 `Stems 分軌方式` 都可用；受保護的音訊串流不會被觸碰。
- **設定重新變回點選按鈕**；保留 `- / +` 的地方，`+` 始終表示增加。
- **新增（預設關閉）**：一體機的 `設定 → 混音器 → 輸出 EQ`，SC LIVE 4 / SC LIVE 2 的 `設定 → 麥克風 / Aux → 麥克風效果`，以及 32 位元機型的 `設定檔 → 播放 → 分軌效果打擊墊`。
- **效果與 DVS**：Beats、Feedback 與 Frequency 重新作用於每個 PX 效果，Space (PX) 聽得到了；DVS 碟軌直接跟隨唱片，並自己找到輸入。
- **其他**：列表更快，多出約 100 MB 閒置記憶體；`設定檔 → 曲庫 → 分析歌單` 預設關閉，並改用 Engine 自己的分析；曲目資訊重新能開啟鍵盤；點一下螢幕即可跳過開機短片；主題 Mod 不再讓播放機卡住。

### 5.4.0.4 r3

已安裝 5.4.0.4 或 5.4.0.4 r2 的播放機在 `設定 → 關於 / 更新 → 更新` 即可升級；版本號仍顯示 5.4.0.4，音樂、曲庫與設定都會保留。

- **PX 效果重新有聲音**：SC LIVE 4 等共用一個效果單元的機型上恢復完整的效果聲音（r2 中幾乎無聲）。
- **Windows 上的 rekordbox 7.3 透過 Pro DJ Link 載入曲目**：不再提示「Track download failed」；**rekordbox 音樂資料夾** 可填寫多個資料夾，以 `;` 分隔。
- **分軌**：**官方引擎** 下，在原廠串流（SoundCloud Go+、Apple Music、Amazon Music）與真實 TIDAL 曲目上左滑點 **分軌 Stems** 會重新交給 Engine 自己的分軌；網頁主控台 **碟機 → 分軌音質** 新增 **高**（`htdemucs_ft`），用於支援它的區域網路電腦或伺服器。
- **效果列表**：Mixstream Pro / Pro+ / Pro Go 顯示全部 10 個 Touch FX；可在網頁主控台 **碟機 → 效果列表中的節拍效果** 隱藏不用的節拍效果。
- **曲庫**：Track Gain 響度資料也保存在曲庫所在的隨身碟或 SD 卡上；網頁主控台 **擴充 → 從 MP3 檔案匯入 Traktor Cue** 可匯入 Traktor 寫在 MP3 檔案裡的 hot cue、Loop、網格與調性（預設關閉）。
- **其他**：碟機畫面被蓋住且靜止時螢幕休息；在網頁主控台修改 **碟機介面語言** 不再重新啟動 Engine（`極速` 除外）；安裝器在原廠版本號收到空行時會再次詢問。

### 5.4.0.4 r2

已安裝 5.4.0.4 的播放機在 `設定 → 關於 / 更新 → 更新` 即可升級；版本號仍顯示 5.4.0.4，音樂、曲庫與設定都會保留。

- **rekordbox 隨身碟的 hot cue 回來了**：剛插入的 rekordbox 隨身碟上的曲目重新帶著 hot cue 載入，概覽波形也重新取自隨身碟上的 rekordbox 資料（修復 5.4.0.4 的回歸問題）。
- **存取碼與 QR Code 預設隱藏**：`設定 → 關於 / 更新` 點擊 **點擊顯示** 才會顯示主控台存取碼與 QR Code；再點一次、離開頁面、螢幕保護程式啟動或一分鐘後自動隱藏。
- **一代機也能用密碼登入 SSH**：在網頁主控台 **遠端與直播 → SSH 終端存取** 設定 root 密碼（只保存雜湊）或新增公鑰，**刪除密碼** 即可撤銷；全新安裝在新增之前 SSH 保持關閉。
- **大資料夾立即列出**：未登入任何 EngineX 串流服務的播放機不再要等很久。
- **四軌檢視、碟軌頂列與螢幕保護程式**：四軌曲名與演出者恢復原廠字級；`介面縮放` 大於 100% 時頂列文字不再被截斷；原廠螢幕保護程式會調暗整個螢幕。
- **EQ/分軌模式標識改為可選**：預設隱藏，可在 `設定檔 → 播放 → 顯示 EQ/分軌模式標識` 開啟。
- **切到 LINE 不遺失曲目**：PRIME 4 / PRIME 4+（以及 SC LIVE 4 / PRIME 4 G2 的 `Line In`）；**一體機 DVS** 會取正確的輸入，網頁主控台顯示該輸入與電平。
- **SC LIVE 4 的 PX 效果** 會播放所選效果，Beat FX `Reverb` 轉到最大也不再爆音。
- **其他**：開機短片完整播放（點一下螢幕可跳過，自 r4 起有效），切換語言立即生效，安全模式或儲存空間已滿時網頁主控台會說明設定何時生效，保留當機日誌，二代機恢復原廠設定與原廠一致。

### 5.4.0.4

- **點擊波形預覽**：開啟 `設定檔 → 曲庫 → 點擊波形預覽`（預設關閉）後，在任意清單點擊曲目的波形即可從該位置試聽，未選取的曲目列也可以。
- **SoundSwitch 快速存取**：開啟 `設定 → 服務 → SoundSwitch 快速存取`（預設關閉）後，燈光開啟時時鐘旁會出現燈光按鈕，點一下即可開啟 SoundSwitch。
- **效能模式切換前先確認**：在播放機或網頁主控台切換到 `俱樂部`、`精簡` 或 `極速` 前會先說明哪些功能將暫停，被暫停的功能也會標明原因；獨立播放機的 `Layer A 輸出模式` / `Layer B 輸出模式` 改用 `- / +` 步進器。
- **rekordbox 拍線與 B2B 隨身碟**：rekordbox 動態（Dynamic）拍線不再讓 BPM 幾乎每拍都跳動，恆定速度的拍線載入為一整條可整體移動的直線拍線；新插入的 rekordbox 隨身碟準備期間只有這個隨身碟需要等待，其他磁碟與串流照常可用。
- **重新匯出後新增的 rekordbox 歌單重新出現**：在 rekordbox 中新增歌單（最上層或資料夾內）並重新匯出後，播放機會在原本的資料夾裡顯示新歌單，不再把舊目錄重複顯示為 `Folder (rekordbox)` 分支（修復 5.4.0.3 r5 的回歸問題）。
- **碟軌頂列重新顯示曲名與演出者**：修復 5.4.0.3 r5 中頂列只剩時間、調性與 BPM 的問題（常見於調整 `介面縮放` 之後；修復來自 `@sklempert`）。
- **未接時間碼的 DVS 碟軌把轉盤交還給你**：`DVS 碟軌` 已開啟但沒有時間碼輸入時，轉盤重新可以像原廠一樣搓碟和放手，MIXSTREAM PRO 的電平表也重新各自跟隨對應碟軌（修復 5.4.0.3 r5 一體機上的問題）。
- **全新開機動畫**：播放機啟動時播放一段短片，最後停在 EngineX 標誌上。
- **Color FX 即轉即響**：所有帶混音器的機型上，旋鈕一離開中間位置所選 Color FX 立即接管，原廠濾波不再先插進來；各按鍵對應的設定列改為 `Filter 鍵`、`Echo 鍵` 等更短的名稱。
- **SC LIVE 效果燈與打擊墊亮度**：`載入時關閉效果` 現在與按下效果鍵關閉完全一致，效果燈不再一直閃爍（SC LIVE 4、SC LIVE 2、PRIME GO）；SC LIVE 4 的 `打擊墊亮度` 各段都看得出差別。
- **冷啟動後的 Beatport 與更完整的日誌（PRIME 4 G2、SYSTEM ONE）**：開機時網路已就緒也不會讓 Beatport 等 EngineX 服務登出；網頁主控台的 **下載日誌** 會保留整次開機以及上一次開機的紀錄。
- **二代機升級佔用更少空間**：螢幕線上更新會保留未改動的檔案而不再整份複製，電腦安裝器也會依升級包大小產生 USB 傳輸映像，PRIME 4 G2 與 SYSTEM ONE 不會再因空間不足而中止。

### 5.4.0.3 r5（5.4.0.4 測試版）

- **效能模式（`設定 → 裝置 → 效能模式`）**：內建 `標準`、`俱樂部`、`精簡`、`極速` 四段（取代純粹俱樂部演出模式 Mod），並進一步提升一代機預設瀏覽流暢度。
- **全碟軌即時 Stems 與載入曲目增益**：新增 `設定 → 服務 → 即時 Stems`（及網頁主控台開關），支援全系 16 款機型多軌同時分軌；`設定檔 → 播放 → 載入曲目增益` 與 `分析響度` 支援全系 16 款機型自動平衡響度。
- **播放機唯讀隨身碟、64 位元 APFS 與載入設定檔提示**：新增 `設定檔 → 曲庫 → 唯讀媒體`（`插入時詢問` 10 秒插碟彈窗、`始終唯讀`、`始終正常`）、`PRIME 4 G2` / `SYSTEM ONE` 上的 `設定檔 → 曲庫 → APFS 磁碟（唯讀，實驗性）` 以及 `設定 → 裝置 → 載入設定檔提示`（`每次詢問`、`始終確認`、`始終拒絕`）。
- **DVS 時間碼與播放機音訊/轉盤微調**：PRIME 4、PRIME 4+、PRIME 4 G2、SC LIVE 4 與 SYSTEM ONE 新增 `設定檔 → 播放 → DVS 碟軌 1–4`；獨立播放機新增 `設定檔 → 播放 → Layer A 輸出模式` / `Layer B 輸出模式`（`Line 1.228 V`、`Line 0.316 V`）、`輸出重取樣器`（`5.4 Sinc` / `5.3 Cubic`）與 `設定 → 裝置 → 轉盤微調曲線` / `轉盤最大彎音`；32 位元一體機新增 `設定檔 → 播放 → 混響關閉尾音` 並接通 PX Beat FX 旋鈕；最佳化 `±8%` 速度推桿平滑度。
- **Hot Cue 備註、5% 音量步進、SoundCloud Go+ 與自動歌單**：在曲目資訊（Track Info）直接編輯 `Hot Cue 備註`（`Hot Cue 1`–`8`）；**控制中心** 取樣器與藍牙音量改用 5% 步進器；恢復原廠 `SoundCloud`（支援 Go+）並與 `SoundCloud (EngineX)` 並存；新增 `設定 → 服務 → 錄音時自動產生歌單`（獨立播放機支援雙機合併歌單）；修復 RGB 切 3-Band 概覽波形與 SC LIVE 4 效果燈同步；`PRIME 4 G2` 解鎖 `LC6000` 第 3/4 軌。
- **全新官方 Mod**：`雙系統切換`（`dual-os-switch`）、`俄語鍵盤` 與 `希伯來語鍵盤`（`設定 → 裝置 → 鍵盤佈局`），以及可選的 Akai LPD8 控制面板（`rmx-lpd8`）。

### 5.4.0.3

- **啟動更快，慢速隨身碟錄音更穩**：縮短開機時間，向慢速隨身碟錄音後停止、退出或關機不再卡住。
- **可選 BeatGridX 分析引擎**：在 `設定檔 → 曲庫 → 分析引擎` 可選 `Engine`（預設）或 `BeatGridX`，資料夾與歌單支援一鍵 `分析`。
- **Stems 管理與播放機快捷操作**：網頁主控台可統一管理與重算所有 Stems；播放機 Stems 清單支援左滑重算、右滑刪除。
- **17 種 Color FX 與 Mixstream 殘響**：`設定檔 → 播放 → 全域 Color FX 風格` 新增 17 種效果並支援依按鍵指定；Mixstream Pro 系列 `Reverb` 濾波效果恢復出聲。
- **唯讀隨身碟與 Mac APFS 唯讀**：網頁主控台（**設定 → 媒體 / 曲庫 → 唯讀媒體**）或在 rekordbox 隨身碟根目錄與 `PIONEER` 同層建立空資料夾 `ENGINEX-RB-OFF` 即可防寫入（播放機螢幕開關與插碟彈窗見 5.4.0.3 r5）；二代 32 位元機現已支援 Mac `APFS` 唯讀。
- **更多操控與串流改進**：支援 `隱藏 Roll 三連音` 與 `同步保護容差`、OneDrive / Google Drive / Deezer 家庭帳號、`SYSTEM ONE` 直立螢幕排版最佳化與 `LC6000` 接 USB 集線器。

完整更新紀錄與發佈檔案見：[GitHub Releases](https://github.com/Cd1s/EngineX-OS/releases)

---

<a id="install"></a>

## 下載與安裝

### 1. 電腦安裝器（原廠二代機首次必用一次）

- [Windows 10/11 x64](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-windows-amd64.zip)
- [macOS Apple Silicon](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-macos-arm64.zip)
- [macOS Intel](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-macos-amd64.zip)
- [Linux x86_64](https://github.com/Cd1s/EngineX-OS/releases/latest/download/EngineX-Installer-5.4.0.5-linux-amd64.tar.gz)

原廠二代機請先升級至官方 Engine OS `5.4.0+`，拔除所有隨身碟/SD 卡並備份內建音樂（首次 USB 解鎖會清空機身內建儲存空間）。解壓縮後執行 `Install-EngineX.bat` / `.command` / `./install-enginex.sh`。`PRIME 4 G2` 與 `SYSTEM ONE` 寫入完成後需手動關機再開機。

### 2. 一代機——隨身碟直刷（`*-Update.img`）

下載對應檔案，不改名複製到 FAT32 / exFAT 隨身碟根目錄，在播放機上開啟 **設定 → 關於 / 更新 → 韌體更新模式 → 選項 → USB/SD**：

- **Denon DJ SC5000 Prime**：[`SC5000-5.4.0.5-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC5000-5.4.0.5-EngineX-OS-Denon-SC5000-Prime-JP07-Update.img)
- **Denon DJ SC5000M Prime**：[`SC5000M-5.4.0.5-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC5000M-5.4.0.5-EngineX-OS-Denon-SC5000M-Prime-JP08-Update.img)
- **Denon DJ SC6000 Prime**：[`SC6000-5.4.0.5-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC6000-5.4.0.5-EngineX-OS-Denon-SC6000-Prime-JP13-Update.img)
- **Denon DJ SC6000M Prime**：[`SC6000M-5.4.0.5-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SC6000M-5.4.0.5-EngineX-OS-Denon-SC6000M-Prime-JP14-Update.img)
- **Denon DJ PRIME 4**：[`PRIME4-5.4.0.5-EngineX-OS-Denon-PRIME-4-JC11-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4-5.4.0.5-EngineX-OS-Denon-PRIME-4-JC11-Update.img)
- **Denon DJ PRIME 2**：[`PRIME2-5.4.0.5-EngineX-OS-Denon-PRIME-2-JC16-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME2-5.4.0.5-EngineX-OS-Denon-PRIME-2-JC16-Update.img)
- **Denon DJ PRIME GO**：[`PRIMEGO-5.4.0.5-EngineX-OS-Denon-PRIME-GO-JP11-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIMEGO-5.4.0.5-EngineX-OS-Denon-PRIME-GO-JP11-Update.img)
- **Numark Mixstream Pro**：[`MIXSTREAMPRO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPRO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-NH08-Update.img)

### 3. 二代機——隨身碟或螢幕線上更新（`*-Update.img`）

完成首次解鎖後，將下方檔案放進隨身碟升級，或連網點擊 **設定 → 關於 / 更新 → 更新**：

- **Denon DJ SC LIVE 4**：[`SCLIVE4-5.4.0.5-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SCLIVE4-5.4.0.5-EngineX-OS-Denon-SC-LIVE-4-JP21-Update.img)
- **Denon DJ SC LIVE 2**：[`SCLIVE2-5.4.0.5-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SCLIVE2-5.4.0.5-EngineX-OS-Denon-SC-LIVE-2-JP20-Update.img)
- **Denon DJ PRIME 4+**：[`PRIME4PLUS-5.4.0.5-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4PLUS-5.4.0.5-EngineX-OS-Denon-PRIME-4-Plus-JC11S-Update.img)
- **Denon DJ PRIME GO+**：[`PRIMEGOPLUS-5.4.0.5-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIMEGOPLUS-5.4.0.5-EngineX-OS-Denon-PRIME-GO-Plus-JP11S-Update.img)
- **Numark Mixstream Pro+**：[`MIXSTREAMPROPLUS-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPROPLUS-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Plus-NH08S-Update.img)
- **Numark Mixstream Pro Go**：[`MIXSTREAMPROGO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/MIXSTREAMPROGO-5.4.0.5-EngineX-OS-Numark-Mixstream-Pro-Go-NH10-Update.img)
- **Denon DJ PRIME 4 G2**：[`PRIME4G2-5.4.0.5-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/PRIME4G2-5.4.0.5-EngineX-OS-Denon-PRIME-4-G2-JP24-Update.img)
- **Rane SYSTEM ONE**：[`SYSTEMONE-5.4.0.5-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img`](https://github.com/Cd1s/EngineX-OS/releases/latest/download/SYSTEMONE-5.4.0.5-EngineX-OS-Rane-SYSTEM-ONE-RMZ2-Update.img)

**隨時恢復官方系統**：二代機在 `:8080` 網頁主控台點 **解除安裝恢復原廠**；一代機執行安裝器目錄裡的 `Restore-Official-Firmware`。詳細圖文指南見：<https://enginexdj.com>

---

<a id="sponsor"></a>

## 讚賞與支持

<table>
<tr>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-wechat.jpg" height="260" alt="微信讚賞碼"><br>
<b>微信讚賞碼</b><br>
<sub>微信掃碼讚賞</sub>
</td>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-binance-pay.jpg" height="260" alt="Binance Pay 收款碼"><br>
<b>幣安支付 (Binance Pay)</b><br>
<sub>幣安 ID：<code>565380652</code>（0 手續費）</sub>
</td>
<td width="33%" align="center" valign="top">
<img src="./docs/assets/sponsor-evm-usdt.jpg" height="260" alt="USDT EVM 收款碼"><br>
<b>USDT / USDC（EVM 鏈）</b><br>
<sub><code>0x35e0c53dd887b37cd5db0064291f7c5a7442bc91</code></sub>
</td>
</tr>
</table>

<div align="center">
<sub>GPL-3.0-or-later · EngineX OS 是獨立的開源專案，與 inMusic Brands、Denon DJ、Numark 或 Rane 無關。本儲存庫不散佈任何受版權保護的原廠韌體二進位檔案。</sub>
</div>
