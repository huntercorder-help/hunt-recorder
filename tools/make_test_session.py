#!/usr/bin/env python3
"""Draws a make-believe play session for testing the analyser.

Nothing here comes from the game: scenery is noise and the emblems are simple
shapes. Only positions, colours and timing follow the real screens.

    python3 tools/make_test_session.py out.mkv [WxH] [fps] [gop] [failed]
With "failed", failed quests show a result with a time as well, as the game does.
Writes out.json with the right answers next to the video.
"""
import sys, json, math, subprocess, wave, os
import numpy as np, cv2
from PIL import Image, ImageDraw, ImageFont

out = sys.argv[1]; W, H = map(int, (sys.argv[2] if len(sys.argv) > 2 else '1920x1080').split('x'))
FPS = int(sys.argv[3]) if len(sys.argv) > 3 else 30; GOP = int(sys.argv[4]) if len(sys.argv) > 4 else FPS
rng = np.random.default_rng(11)
CJK = '/usr/share/fonts/opentype/noto/NotoSansCJK-Medium.ttc'; NUM = '/usr/share/fonts/truetype/google-fonts/ofl/opensans/OpenSans[wdth,wght].ttf'

def font(path, px, idx=0):
    f = ImageFont.truetype(path, int(px), index=idx)
    if path == NUM: f.set_variation_by_axes([600, 100] if f.get_variation_axes()[0]['minimum'] > 90 else [100, 600])
    return f
def sprite(text, path, px, color, idx=0, stroke=0):
    f = font(path, px, idx); b = f.getbbox(text, stroke_width=stroke); w, h = b[2]-b[0]+8, b[3]-b[1]+8
    im = Image.new('RGBA', (w, h)); ImageDraw.Draw(im).text((4-b[0], 4-b[1]), text, font=f, fill=color, stroke_width=stroke, stroke_fill=(0, 0, 0, 160))
    return np.asarray(im).astype(np.float32)
def blit(fr, sp, cx, cy, anchor='c', alpha=1.0):
    h, w = sp.shape[:2]; x = int(round(cx-(w/2 if anchor == 'c' else 0 if anchor == 'l' else w))); y = int(round(cy-h/2))
    x0, y0, x1, y1 = max(x, 0), max(y, 0), min(x+w, W), min(y+h, H)
    if x1 <= x0 or y1 <= y0: return
    s = sp[y0-y:y1-y, x0-x:x1-x]; a = s[..., 3:]/255*alpha; r = fr[y0:y1, x0:x1]
    r[:] = (r*(1-a) + s[..., :3]*a).astype(np.uint8)

def scene(c0, c1, c2, seed):
    g = np.random.default_rng(seed); h, w = H//2+120, W//2+900; n = np.zeros((h, w), np.float32)
    for o, k in ((6, 1.), (14, .6), (36, .4), (90, .25), (200, .15)):
        n += cv2.resize(g.normal(0, 1, (max(2, h*o//400), max(2, w*o//400))).astype(np.float32), (w, h), interpolation=cv2.INTER_CUBIC)*k
    n = (n-n.min())/(n.max()-n.min()); t = np.linspace(0, 1, h)[:, None]
    a = np.array(c0, np.float32)*(1-n[..., None]) + np.array(c1, np.float32)*n[..., None]
    a = a*(1-t[..., None]*.6) + np.array(c2, np.float32)*t[..., None]*.6
    return cv2.resize(np.clip(a, 0, 255).astype(np.uint8), (W+1600, H+240), interpolation=cv2.INTER_LINEAR)
SC = {'desert': scene((150, 120, 80), (222, 190, 130), (236, 200, 120), 1), 'forest': scene((20, 50, 18), (110, 165, 60), (60, 90, 40), 2),
      'water': scene((20, 70, 80), (70, 170, 175), (30, 110, 120), 3), 'cave': scene((25, 22, 30), (90, 80, 85), (50, 40, 45), 4), 'camp': scene((60, 45, 35), (190, 150, 110), (90, 70, 50), 5)}

cx = W/2
def feathers(kind):
    """Emblem sprites at full size, drawn 3x and shrunk."""
    s = 3; u = H*s; im = Image.new('RGBA', (int(.72*u), int(.62*u))); d = ImageDraw.Draw(im); ox, oy = .36*u, .31*u
    if kind == 'start':
        c = (60, 214, 208, 255)
        for sgn in (-1, 1):
            for i, (a, l, w) in enumerate(((12, .235, .030), (-4, .20, .020), (-24, .17, .022), (-46, .16, .030), (28, .16, .026))):
                r = math.radians(a); x, y = math.cos(r)*l*u*sgn, math.sin(r)*l*u*.62
                px, py = -math.sin(r)*w*u*.5, math.cos(r)*w*u*.5*sgn
                d.polygon([(ox+x*.25, oy+y*.25), (ox+x*.85+px, oy+y*.85+py), (ox+x, oy+y), (ox+x*.85-px, oy+y*.85-py)], fill=c)
        for a in range(0, 360, 30): d.ellipse([ox+math.cos(math.radians(a))*.045*u-.012*u, oy-.095*u+math.sin(math.radians(a))*.035*u-.012*u, ox+math.cos(math.radians(a))*.045*u+.012*u, oy-.095*u+math.sin(math.radians(a))*.035*u+.012*u], fill=c)
        for t, y, p in (('QUEST', -.012, .042), ('START', .040, .062)):
            f = font(NUM, p*u); d.text((ox, oy+y*u), t, font=f, fill=(196, 252, 248, 255), anchor='mm', stroke_width=int(.004*u), stroke_fill=(20, 150, 150, 255))
    else:
        c, hi = ((238, 210, 62, 255), (255, 250, 226, 255)) if kind == 'clear' else ((222, 60, 104, 255), (255, 206, 214, 255))
        R = .235*u
        if kind == 'clear':
            for r, w in ((1, .020), (.86, .010)): d.ellipse([ox-R*r, oy-R*r, ox+R*r, oy+R*r], outline=c, width=int(w*u))
            for a in range(0, 360, 12):
                q = math.radians(a); d.line([ox+math.cos(q)*R*.9, oy+math.sin(q)*R*.9, ox+math.cos(q+.12)*R*1.08, oy+math.sin(q+.12)*R*1.08], fill=c, width=int(.006*u))
        else:
            for sx in (-1, 1):
                for sy in (-1, 1):
                    for k in range(5): d.line([ox+sx*.23*u, oy+sy*(.24-k*.022)*u, ox+sx*(.05+k*.022)*u, oy+sy*(.15+.012*k)*u], fill=c, width=int(.011*u))
        for t, y, p in (('QUEST', -.045, .070), ('CLEARED' if kind == 'clear' else 'FAILED', .040, .088)):
            f = font(NUM, p*u); d.text((ox, oy+y*u), t, font=f, fill=hi, anchor='mm', stroke_width=int(.004*u), stroke_fill=c)
    im = im.resize((im.width//s, im.height//s), Image.LANCZOS); return np.asarray(im).astype(np.float32)
EM = {k: feathers(k) for k in ('start', 'clear', 'fail')}

def shade(fr, x0, y0, x1, y1, a=.62):
    r = fr[int(y0):int(y1), int(x0):int(x1)]; r[:] = (r*(1-a) + np.array((44, 38, 22))*a).astype(np.uint8)
cache = {}
def T(text, px, color=(236, 236, 228, 255), num=False, stroke=2):
    k = (text, px, color, num)
    if k not in cache: cache[k] = sprite(text, NUM if num else CJK, px, color, 0 if num else 3, stroke if H >= 900 else 1)
    return cache[k]
STAR = sprite('★', CJK, .021*H, (240, 96, 58, 255), 3)

def panel(fr, q, phase):
    shade(fr, cx-.27*H, .09*H, cx+.27*H, .29*H if phase == 'money' else .52*H)
    for i in range(q['stars']): blit(fr, STAR, cx+(i-(q['stars']-1)/2)*.019*H, .1305*H)
    blit(fr, T(q['title'], .0215*H, (236, 214, 182, 255)), cx, .1600*H)
    cv2.line(fr, (int(cx-.24*H), int(.180*H)), (int(cx+.24*H), int(.180*H)), (30, 26, 16), max(1, H//540))
    cv2.circle(fr, (int(cx), int(.213*H)), int(.020*H), (120, 60, 190), -1)
    blit(fr, T('通關時間', .0185*H), cx-.022*H, .2585*H, 'r')
    ms = q['ms']; t = '%02d\'%02d"%02d' % (ms//60000, ms//1000 % 60, ms//10 % 100)
    # digits sit on a fixed grid, as in the game
    x = .0207; f = font(NUM, .0212*H)
    for ch in t:
        adv = {"'": .0040, '"': .0083}.get(ch, .01204)
        sp = T(ch, .0212*H, num=True); yy = .2585*H - (.0040*H if ch in '\'"' else 0)
        blit(fr, sp, cx+(x+adv/2)*H, yy); x += adv
    if phase == 'money':
        shade(fr, cx-.79*H, .335*H, cx+.79*H, .46*H); shade(fr, cx-.79*H, .475*H, cx+.79*H, .59*H)
        blit(fr, T('獎金', .021*H, (240, 190, 90, 255)), cx-.62*H, .40*H); blit(fr, T('16740', .023*H, (250, 222, 140, 255), True), cx-.23*H, .40*H)
        blit(fr, T('力竭次數', .019*H, (232, 80, 90, 255)), cx+.377*H, .381*H); blit(fr, T('11160z', .0195*H, (250, 222, 140, 255), True), cx+.39*H, .4185*H)
        blit(fr, T('x', .016*H, num=True), cx+.4555*H, .420*H); blit(fr, T(str(q['faints']), .0212*H, num=True), cx+.4755*H, .4187*H)
        blit(fr, T('參加人數', .019*H), cx+.655*H, .381*H); blit(fr, T(str(q['party']), .0212*H, num=True), cx+.6560*H, .4187*H)
    else:
        shade(fr, cx+.29*H, .09*H, cx+.85*H, .85*H)
        for i in range(8): cv2.rectangle(fr, (int(cx+(.32+.065*i)*H), int(.165*H)), (int(cx+(.36+.065*i)*H), int(.205*H)), (150, 146, 120), 2)

def hud(fr, hp, t):
    x0, x1 = .0786*H, .0786*H+.436*H*hp; y = .058*H; n = int(x1-x0)
    if n > 4:
        xs = np.arange(n)
        for ph, am in ((0, .010), (2.1, .008)):
            ys = y + np.sin(xs/(.045*H)+t*5+ph)*am*H*np.sin(np.pi*xs/n)
            p = np.stack([x0+xs, ys], 1).astype(np.int32); cv2.polylines(fr, [p], False, (24, 120, 44), max(3, H//150), cv2.LINE_AA); cv2.polylines(fr, [p], False, (64, 240, 110), max(2, H//360), cv2.LINE_AA)
    cv2.line(fr, (int(x1), int(y-.016*H)), (int(x1), int(y+.016*H)), (250, 240, 170), 2, cv2.LINE_AA)
    cv2.line(fr, (int(x0), int(.086*H)), (int(x0+.33*H), int(.086*H)), (236, 206, 60), max(2, H//300), cv2.LINE_AA)
    cv2.circle(fr, (int(.18*H), int(.865*H)), int(.085*H), (70, 60, 40), -1); cv2.circle(fr, (int(.18*H), int(.865*H)), int(.085*H), (150, 50, 60), 3)

# ---- the script of the session -------------------------------------------
A = dict(title='歷戰鎖刃龍的調查', stars=8, party=1); B = dict(title='歷戰煌雷龍的調查', stars=8, party=1); C = dict(title='沙海中的獵影', stars=5, party=4)
ev = []; truth = []; t = 7.0
def quest(q, secs, scene_, hits, result, faints=0, panel_after=False, emblem=True):
    global t
    ms = int(round(secs*1000/10)*10); e = dict(q, ms=ms, faints=faints, t0=t, scene=scene_, hits=hits, result=result); t1 = t+ms/1000
    truth.append(dict(result=result, start=round(t, 3), ms=ms if result == 'clear' else None, title=q['title'], stars=q['stars'], faints=faints, party=q['party'], hits=len(hits), end=round(t1, 3)))
    ev.append(e)
    if result == 'clear': e['emb'] = t1+6; e['pose'] = e['emb']+2.2; e['money'] = e['pose']+2.2; e['items'] = e['money']+2.6; e['done'] = e['items']+2.8; t = e['done']+5
    elif result == 'fail' and panel_after: e['emb'] = t1 if emblem else 1e9; e['money'] = t1+5; e['items'] = t1+8; e['done'] = t1+11; e['stars'] = 0; t = e['done']+5
    elif result == 'fail': e['emb'] = t1; e['done'] = t1+3; t = e['done']+5
    else: e['done'] = t1; t = t1+4
if len(sys.argv) > 5:
    quest(A, 14.43, 'forest', [(6, .22)], 'clear')
    quest(B, 16.0, 'desert', [(4, .3), (8, .3), (12, .3)], 'fail', faints=3, panel_after=True)
    quest(A, 12.5, 'forest', [(5, .3)], 'fail', faints=1, panel_after=True, emblem=False)
    quest(A, 13.87, 'forest', [(9, .18)], 'clear')
else:
  quest(A, 25.43, 'forest', [(6, .22), (14.5, .35)], 'clear')
  quest(B, 16.0, 'desert', [(4, .3), (8, .3), (12, .3)], 'fail')
  quest(A, 9.0, 'forest', [(5, .5)], 'reset')
  quest(A, 21.87, 'forest', [(11, .18)], 'clear')
  quest(C, 31.05, 'water', [(3, .2), (9, .25), (15, .4), (22, .2)], 'clear', faints=1)
  quest(B, 18.32, 'desert', [], 'clear')
DUR = t; N = int(DUR*FPS)

def hp_at(q, lt):
    hp = .92
    for at, d in q['hits']:
        if lt >= at: hp = max(.06, hp-d); hp = min(.92, hp+max(0, lt-at-2.5)*.055)
    return hp

wav = out.rsplit('.', 1)[0]+'.wav'; sr = 48000; a = rng.normal(0, 260, int(DUR*sr)).astype(np.float32)
for q in ev:
    i0, i1 = int(q['t0']*sr), int((q['t0']+q['ms']/1000)*sr); tt = np.arange(i1-i0)/sr
    a[i0:i1] += 5200*np.sin(2*np.pi*70*tt)*(.6+.4*np.sin(tt*2)) + rng.normal(0, 1500, i1-i0)
    for at, _ in q['hits']: j = i0+int(at*sr); k = np.arange(sr//3); a[j:j+len(k)] += 14000*np.exp(-k/4000.)*np.sin(2*np.pi*140*k/sr)
with wave.open(wav, 'wb') as w: w.setnchannels(1); w.setsampwidth(2); w.setframerate(sr); w.writeframes(np.clip(a, -32000, 32000).astype('<i2').tobytes())
ff = subprocess.Popen(['ffmpeg', '-v', 'error', '-y', '-f', 'rawvideo', '-pix_fmt', 'rgb24', '-s', f'{W}x{H}', '-r', str(FPS), '-i', '-', '-i', wav, '-c:v', 'libx264', '-preset', 'veryfast', '-crf', '21',
    '-g', str(GOP), '-keyint_min', str(GOP), '-sc_threshold', '0', '-pix_fmt', 'yuv420p', '-c:a', 'aac', '-b:a', '160k', '-shortest', out], stdin=subprocess.PIPE)
for i in range(N):
    tm = i/FPS; q = next((q for q in ev if q['t0']-2 <= tm < q['done']), None)
    sc = SC[q['scene'] if q else 'camp']; ox = int(800+780*math.sin(tm*.21+math.sin(tm*.9)*.25)); oy = int(120+110*math.sin(tm*.33))
    fr = np.ascontiguousarray(sc[oy:oy+H, ox:ox+W])
    if q and tm >= q['t0']:
        lt = tm-q['t0']; fight = lt < q['ms']/1000
        mx, my = cx+math.sin(tm*1.3)*.35*H, .62*H+math.sin(tm*2.1)*.04*H
        if tm < q.get('money', 1e9): cv2.ellipse(fr, (int(mx), int(my)), (int(.22*H), int(.13*H)), math.sin(tm)*20, 0, 360, (70, 62, 58), -1, cv2.LINE_AA); cv2.circle(fr, (int(cx-.1*H), int(.75*H)), int(.05*H), (160, 130, 90), -1, cv2.LINE_AA)
        if fight or (q['result'] == 'clear' and tm < q['emb']): hud(fr, hp_at(q, min(lt, q['ms']/1000)), tm)
        if lt < 2.9: blit(fr, EM['start'], cx, .185*H, alpha=min(1, lt/.25, (2.9-lt)/.3))
        if fight and any(0 <= lt-at < .12 for at, _ in q['hits']): fr[:] = cv2.addWeighted(fr, .6, np.full_like(fr, 255), .4, 0)
        if q['result'] == 'clear':
            if q['emb'] <= tm < q['pose']: blit(fr, EM['clear'], cx, .48*H, alpha=min(1, (tm-q['emb'])/.2))
            elif q['pose'] <= tm < q['money']: fr[:] = (fr*.7).astype(np.uint8); blit(fr, EM['clear'], cx-.42*H, .48*H)
            elif q['money'] <= tm < q['items']: panel(fr, q, 'money')
            elif q['items'] <= tm < q['done']: panel(fr, q, 'items')
        elif q['result'] == 'fail' and tm >= q.get('money', 1e9): panel(fr, q, 'money' if tm < q['items'] else 'items')
        elif q['result'] == 'fail' and tm >= q['emb']: blit(fr, EM['fail'], cx, .49*H, alpha=min(1, (tm-q['emb'])/.2))
    elif q is None:
        shade(fr, .05*W, .1*H, .45*W, .9*H, .5)
        for k in range(9): blit(fr, T('狩獵準備 道具 裝備', .022*H), .08*W, (.16+.08*k)*H, 'l')
    ff.stdin.write(fr.tobytes())
ff.stdin.close(); ff.wait(); os.remove(wav)
json.dump(dict(duration=round(DUR, 2), hunts=truth), open(out.rsplit('.', 1)[0]+'.json', 'w'), ensure_ascii=False, indent=1)
print('wrote', out, '%.1fs' % DUR, len(truth), 'quests')
