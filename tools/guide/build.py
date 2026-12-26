#!/usr/bin/env python3
"""Makes the picture guides in docs/ (needs Google Chrome). Run: python3 tools/guide/build.py"""
import html, pathlib, subprocess, sys, tempfile

HERE = pathlib.Path(__file__).resolve().parent
OUT = HERE.parent.parent / "docs"

# Per language: file name, fonts, then every text in reading order.
GUIDES = {
    "en": dict(file="Guide English", font='"Fira Sans"',
        title="Hunt Recorder", lead="Records Monster Hunter Wilds while you play, then shows every hunt with its time, hits and personal best.",
        h1="Install it",
        p1="Open <b>HuntRecorder-Setup.exe</b>. Windows will probably show a blue box, because this is a small free app without a paid signature.",
        box=("Windows protected your PC", "Windows does not know this app yet.", "More info", "Run anyway", "Don't run"),
        a1="Choose <b>More info</b>", b1="Then choose <b>Run anyway</b>",
        note="Do this only if the file came straight from the person who shares Hunt Recorder with you. If Windows shows any other warning, or there is no “Run anyway”, stop and ask that person. Never switch your protection off for it.",
        sketch="A drawing. The real box looks a little different.",
        h2="Set it up once",
        s2=["<b>Get FFmpeg.</b> The free program that writes the video, about 110 MB. The app downloads it for you.", "<b>Record a test.</b> Five seconds, to see that picture and sound work.", "<b>Tell it how you play.</b> Choose the language of the game’s text and your weapon."],
        h3="Play",
        s3=["Open Hunt Recorder before you play. It waits next to the clock. Settings can open it with Windows, if you like.", "Start the game. Recording begins and ends with it.", "Want a hunt as its own video? Press <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>F8</kbd> when the result is on screen.", "Quit the game. The app then finds every hunt in the recording."],
        h4="See how it went", p4="Each block is one hunt. Gold is a clear, violet a personal best, striped a failed quest, and a grey outline a quest you gave up. Click one to open it.",
        p5="The hunt page has the video, your health, every hit, and a short report on what to try next.",
        c5=["<b>Result picture</b> makes an image for your chat.", "<b>Save this hunt</b> makes a video of that hunt alone.", "<b>Compare both runs</b> plays two clears side by side."],
        sample="The blurred picture stands in for the game.",
        h7="See why you fainted", p7="The app finds every moment you ran out of health, and the hits before it.",
        c7=["<b>Click a skull</b> on the timeline to watch the last seconds before that faint.", "<b>Click a hit</b> in the list to see it. The number is the health it cost you, out of 150 at most.", "<b>Make a clip</b> saves the scene as a short video.", "<b>Click or drag</b> on the hunt bar to go to any point. A flag marks the moment the monster was defeated."],
        n7="It shows the scene and the damage. It cannot tell which attack hit you or what you should have done.",
        h5="If something goes wrong",
        s5=["Wrong time or quest name: open the hunt and correct it.", "New versions install by themselves. To get one at once: Settings, <b>Check for updates</b>. The window closes and opens again.", "A new version causes trouble: Settings, <b>Go back</b>.", "Anything else: Settings, <b>Report a problem</b>. Send it on GitHub, or copy it for the person who shares the app with you. Nothing is sent by itself."],
        h6="Good to know",
        s6=["The app only films the screen. It never touches the game’s program, memory or files, and never presses anything.", "Voice chat inside the game is recorded with the game’s sound. Ask the people you talk to first. Your microphone is off.", "Posting a video? Add something of your own, such as voice or captions, keep it free to watch, and show nothing unreleased. Capcom’s rules: capcom.com/video-policy", "Capcom warns about “external tools” in ranked time quests without saying what counts. The most careful way is to quit this app before those.", "You may pass the app on unchanged and for free. Changing it needs the author’s written permission (LICENSE.txt).", "You use the app at your own risk. As far as the law allows, the author is not responsible for account bans, legal problems or lost data.", "To remove the app: Windows Settings, Apps, Hunt Recorder. Your videos stay."],
        foot="A free, fan-made tool. Not made, approved or supported by Capcom."),
    "ja": dict(file="Guide Japanese", font='"Fira Sans", "Noto Sans CJK JP"',
        title="Hunt Recorder", lead="モンスターハンターワイルズのプレイを録画し、すべての狩猟をタイム、被弾、自己ベストとともに表示します。",
        h1="インストール",
        p1="<b>HuntRecorder-Setup.exe</b> を開きます。有料の署名がない小さな無料アプリのため、Windows が青い画面を表示することがあります。",
        box=("Windows によって PC が保護されました", "Windows はこのアプリをまだ認識していません。", "詳細情報", "実行", "実行しない"),
        a1="<b>詳細情報</b>を選ぶ", b1="次に<b>実行</b>を選ぶ",
        note="Hunt Recorder を配布している本人から直接受け取ったファイルの場合だけ、この操作をしてください。別の警告が出たときや「実行」がないときは中止し、その人に確認してください。保護機能は絶対にオフにしないでください。",
        sketch="イラストです。実際の画面とは少し異なります。",
        h2="最初に一度だけ設定",
        s2=["<b>FFmpeg を入手。</b>動画を書き出す無料プログラムです（約 110 MB）。アプリがダウンロードします。", "<b>テスト録画をする。</b>5 秒間録画し、映像と音声を確認します。", "<b>プレイスタイルを設定。</b>ゲームのテキスト言語と武器を選びます。"],
        h3="プレイする",
        s3=["ゲームの前に Hunt Recorder を開きます。時計の横で待機します。設定で Windows と同時に開くこともできます。", "ゲームを起動します。録画はゲームと同時に始まり、同時に終わります。", "狩猟を 1 本の動画にしたいときは、リザルト画面で <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>F8</kbd> を押します。", "ゲームを終了すると、録画の中からすべての狩猟を探します。"],
        h4="結果を見る", p4="1 つのブロックが 1 回の狩猟です。金色はクリア、紫は自己ベスト、しま模様は失敗、灰色の枠はリタイアです。クリックすると開きます。",
        p5="狩猟のページには、動画、体力、すべての被弾、次に試すことの短いレポートがあります。",
        c5=["<b>リザルト画像</b>：チャット用の画像を作ります。", "<b>この狩猟を保存</b>：その狩猟だけの動画を作ります。", "<b>2 つの狩猟を比較</b>：2 つのクリアを並べて再生します。"],
        sample="ぼかした映像はゲーム画面の代わりです。",
        h7="力尽きた原因を見る", p7="体力がなくなった場面と、その前の被弾をすべて見つけます。",
        c7=["タイムラインの<b>ドクロをクリック</b>すると、力尽きる直前の数秒を再生します。", "一覧の<b>被弾をクリック</b>すると、その場面を見られます。数字は失った体力です（最大 150）。", "<b>クリップを作る</b>で、その場面を短い動画として保存します。", "狩猟のバーを<b>クリックまたはドラッグ</b>すると、好きな場面に移動できます。旗はモンスターを倒した時点です。"],
        n7="わかるのは場面とダメージだけです。どの攻撃を受けたか、どうすべきだったかまでは判断できません。",
        h5="うまくいかないとき",
        s5=["タイムやクエスト名が違う：狩猟を開いて修正します。", "新しいバージョンは自動でインストールされます。すぐに入れたいときは、設定の<b>更新を確認</b>を押します。ウィンドウは一度閉じて、また開きます。", "新しいバージョンに問題がある：設定の<b>戻す</b>ボタンを使います。", "そのほか：設定の<b>問題を報告</b>から GitHub に送るか、レポートをコピーしてアプリをくれた人に渡してください。自動では送信されません。"],
        h6="知っておいてほしいこと",
        s6=["アプリは画面を録画するだけです。ゲームのプログラム、メモリ、ファイルには触れず、キー操作もしません。", "ゲーム内のボイスチャットは、ゲームの音声と一緒に録音されます。先に相手の了承を得てください。マイクはオフです。", "動画を公開するときは、音声や字幕など自分の要素を加え、無料で見られるようにし、未公開の内容は載せないでください。カプコンのガイドライン：capcom.com/video-policy", "カプコンはランキング対象のタイムアタックでの「外部ツール」について警告していますが、対象の範囲は示していません。心配な場合は、その前にこのアプリを終了してください。", "変更せず、無料であれば、アプリを人に渡してもかまいません。改変には作者の書面による許可が必要です（LICENSE.txt）。", "ご利用は自己責任でお願いします。法律で認められる範囲で、アカウントの停止、法的な問題、データの消失について、作者は責任を負いません。", "削除するには：Windows の設定、アプリ、Hunt Recorder。動画は残ります。"],
        foot="無料のファンメイドツールです。カプコンが制作、承認、サポートするものではありません。"),
    "zh-Hant": dict(file="Guide Traditional Chinese", font='"Fira Sans", "Noto Sans CJK TC"',
        title="Hunt Recorder", lead="在你遊玩《魔物獵人 荒野》時錄影，再列出每場狩獵的時間、被擊中次數和個人最佳。",
        h1="安裝",
        p1="開啟 <b>HuntRecorder-Setup.exe</b>。這是沒有付費簽章的免費小程式，所以 Windows 很可能會顯示藍色視窗。",
        box=("Windows 已保護您的電腦", "Windows 還不認識這個程式。", "其他資訊", "仍要執行", "不要執行"),
        a1="按<b>其他資訊</b>", b1="再按<b>仍要執行</b>",
        note="只有在檔案是由分享 Hunt Recorder 的人直接給你時，才這樣做。如果出現其他警告，或沒有「仍要執行」，請停下來問對方。千萬不要為了它關閉電腦的防護。",
        sketch="此為示意圖，實際視窗略有不同。",
        h2="首次設定",
        s2=["<b>取得 FFmpeg。</b>負責寫入影片的免費程式，約 110 MB，由程式自動下載。", "<b>錄製測試。</b>錄五秒，確認畫面和聲音正常。", "<b>設定遊玩方式。</b>選擇遊戲文字語言和你的武器。"],
        h3="開始遊玩",
        s3=["遊玩前先開啟 Hunt Recorder，它會在時鐘旁等待。也可以在設定中讓它隨 Windows 啟動。", "啟動遊戲。錄影會隨遊戲開始和結束。", "想把某場狩獵存成獨立影片？在結果畫面按 <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>F8</kbd>。", "結束遊戲後，程式會找出錄影中的每場狩獵。"],
        h4="查看結果", p4="每個色塊是一場狩獵。金色是完成，紫色是個人最佳，斜紋是任務失敗，灰框是放棄。點一下即可開啟。",
        p5="狩獵頁面有影片、體力、每次被擊中的時刻，以及下次可以嘗試什麼的簡短報告。",
        c5=["<b>結果圖片</b>：製作可貼到聊天室的圖片。", "<b>儲存此狩獵</b>：只把這場狩獵存成影片。", "<b>比較兩場狩獵</b>：並排播放兩次完成的狩獵。"],
        sample="模糊的畫面代替遊戲畫面。",
        h7="查看為什麼力竭", p7="程式會找出每次體力歸零的時刻，以及之前受到的攻擊。",
        c7=["<b>點一下骷髏</b>，觀看該次力竭前的最後幾秒。", "<b>點一下清單中的受擊</b>，查看該時刻。數字是失去的體力，最多 150。", "<b>製作片段</b>：把這一幕存成短片。", "在狩獵橫條上<b>點擊或拖曳</b>，可前往任何時刻。旗子代表擊敗魔物的時刻。"],
        n7="程式只能顯示畫面和傷害，無法判斷你中了哪一招，或應該怎麼做。",
        h5="遇到問題時",
        s5=["時間或任務名稱不對：開啟該狩獵並修正。", "新版本會自動安裝。想立即更新，可在設定中按<b>檢查更新</b>，視窗會關閉並重新開啟。", "新版本出現問題：在設定中按<b>回到</b>上一個版本。", "其他問題：在設定中按<b>回報問題</b>，可在 GitHub 送出，或複製報告傳給分享程式的人。程式不會自動傳送。"],
        h6="須知",
        s6=["程式只錄製畫面，不會接觸遊戲的程式、記憶體或檔案，也不會代按任何按鍵。", "遊戲內的語音聊天會隨遊戲聲音一起錄下，請先徵得對方同意。你的麥克風預設關閉。", "公開影片時，請加入自己的內容（例如旁白或字幕），讓人免費觀看，且不要包含未公開的內容。Capcom 的規定：capcom.com/video-policy", "Capcom 對排名計時任務中的「外部工具」提出警告，但沒有說明範圍。最謹慎的做法是在進行這類任務前先結束此程式。", "你可以免費轉傳未經修改的程式。修改程式需要作者的書面許可（LICENSE.txt）。", "使用風險由你自行承擔。在法律允許的範圍內，對於帳號遭封鎖、法律問題或資料遺失，作者概不負責。", "移除方式：Windows 設定、應用程式、Hunt Recorder。影片會保留。"],
        foot="免費的玩家自製工具，並非由 Capcom 製作、認可或支援。"),
}

CSS = """
@page { size: A4; margin: 15mm 16mm 14mm; }
* { box-sizing: border-box; }
body { margin: 0; font: 11pt/1.5 FONT, sans-serif; color: #1e2826; }
.page { break-after: page; } .page:last-child { break-after: auto; }
h1 { margin: 0; font-size: 30pt; font-weight: 400; line-height: 1.15; }
.lead { margin: 4pt 0 0; font-size: 13pt; color: #4c5b56; max-width: 150mm; }
h2 { margin: 20pt 0 6pt; padding-top: 8pt; border-top: 1.5pt solid #1e2826; font-size: 17pt; font-weight: 500; line-height: 1.25; }
.page > h2:first-child { margin-top: 0; }
p { margin: 0 0 8pt; } b { font-weight: 600; }
ol, ul { margin: 0; padding-left: 16pt; } li { margin-bottom: 6pt; padding-left: 3pt; }
img { display: block; width: 100%; border: .75pt solid #1e2826; }
.small { font-size: 9.5pt; color: #5c6a65; margin: 5pt 0 0; }
.boxes { display: grid; grid-template-columns: 1fr 1fr; gap: 9mm; margin: 10pt 0 0; }
.boxes p { margin: 0 0 5pt; }
.win { height: 47mm; padding: 6mm; background: #1464a5; color: #fff; position: relative; font-size: 9.5pt; line-height: 1.45; }
.win strong { display: block; margin-bottom: 5pt; font-size: 13pt; font-weight: 400; line-height: 1.25; }
.win u { position: relative; }
.win .btns { position: absolute; right: 6mm; bottom: 6mm; display: flex; gap: 3mm; }
.win .btns span { padding: 3pt 9pt; border: .75pt solid #fff; }
.mark { outline: 2.25pt solid #ffc83d; outline-offset: 3pt; }
.care { margin: 9pt 0 0; padding: 8pt 11pt; border: 1pt solid #b23a55; }
.two { display: grid; grid-template-columns: 76mm 1fr; gap: 9mm; align-items: start; }
.wide { grid-template-columns: 122mm 1fr; gap: 7mm; }
kbd { padding: 0 4pt; border: .75pt solid #1e2826; border-radius: 2pt; font: inherit; font-size: 10pt; }
.foot { margin-top: 18pt; font-size: 9.5pt; color: #5c6a65; }
"""


def items(tag, xs):
    return f"<{tag}>" + "".join(f"<li>{x}</li>" for x in xs) + f"</{tag}>"


def page(lang, g):
    title, text, more, run, dont = map(html.escape, g["box"])
    pic = lambda n, ext="png": (HERE / "pictures" / f"{lang}-{n}.{ext}").as_uri()
    win1 = f'<div class="win"><strong>{title}</strong>{text}<br><br><u class="mark">{more}</u><div class="btns"><span>{dont}</span></div></div>'
    win2 = f'<div class="win"><strong>{title}</strong>{text}<div class="btns"><span class="mark">{run}</span><span>{dont}</span></div></div>'
    return f"""<!doctype html><html lang="{lang}"><meta charset="utf-8"><title>{g['title']}</title><style>{CSS.replace('FONT', g['font'])}</style>
<div class="page"><h1>{g['title']}</h1><p class="lead">{g['lead']}</p>
<h2>1. {g['h1']}</h2><p>{g['p1']}</p>
<div class="boxes"><div><p>{g['a1']}</p>{win1}</div><div><p>{g['b1']}</p>{win2}</div></div><p class="small">{g['sketch']}</p>
<p class="care">{g['note']}</p>
<h2>2. {g['h2']}</h2><div class="two"><img src="{pic('setup')}">{items('ol', g['s2'])}</div></div>
<div class="page"><h2>3. {g['h3']}</h2>{items('ol', g['s3'])}
<h2>4. {g['h4']}</h2><p>{g['p4']}</p><img src="{pic('list')}"><p style="margin-top:14pt">{g['p5']}</p><div class="two wide"><div><img src="{pic('hunt', 'jpg')}"><p class="small">{g['sample']}</p></div>{items('ul', g['c5'])}</div></div>
<div class="page"><h2>5. {g['h7']}</h2><p>{g['p7']}</p><img src="{pic('faint', 'jpg')}"><div style="margin-top:12pt">{items('ul', g['c7'])}</div><p class="small">{g['n7']} {g['sample']}</p></div>
<div class="page"><h2>{g['h5']}</h2>{items('ul', g['s5'])}<h2>{g['h6']}</h2>{items('ul', g['s6'])}<p class="foot">{g['foot']}</p></div></html>"""


for lang, g in GUIDES.items():
    with tempfile.TemporaryDirectory() as tmp:
        src = pathlib.Path(tmp) / "guide.html"
        src.write_text(page(lang, g), encoding="utf-8")
        out = OUT / f"{g['file']}.pdf"
        subprocess.run(["google-chrome", "--headless", "--no-sandbox", "--no-pdf-header-footer", f"--print-to-pdf={out}", src.as_uri()], check=True, stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        print(out.name, out.stat().st_size // 1024, "KB")
