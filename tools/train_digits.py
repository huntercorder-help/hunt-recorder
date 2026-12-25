#!/usr/bin/env python3
"""Trains internal/vision/digits.bin.

Draws clear times in many fonts over synthetic scenery, damages them the way a
screen recording does (scaling, blur, compression), lets the app's own Go code
cut out the digits, and fits a small network on the result.

    go build -o /tmp/digitstool ./tools/digitstool
    python3 tools/train_digits.py /tmp/digitstool internal/vision/digits.bin
"""
import os, sys, struct, subprocess, tempfile, glob, random
import numpy as np, cv2
from PIL import Image, ImageDraw, ImageFont

TOOL, OUT = sys.argv[1], sys.argv[2]
N = int(sys.argv[3]) if len(sys.argv) > 3 else 14000
rng = random.Random(7); nprng = np.random.default_rng(7)
SCALE = 2160; BOX = (0.010, 0.118, 0.2425, 0.2755); DH = 0.0152
SW, SH = int((BOX[1]-BOX[0])*SCALE+.5), int((BOX[3]-BOX[2])*SCALE+.5)

def fonts():
    pats = ['google-fonts/ofl/opensans/OpenSans[*', 'google-fonts/ofl/sourcesans3/SourceSans3[*', 'google-fonts/ofl/roboto/Roboto[*',
            'google-fonts/ofl/dmsans/DMSans[*', 'google-fonts/ofl/montserrat/Montserrat[*', 'google-fonts/ofl/firasans/FiraSans-*.ttf',
            'crosextra/Carlito-*.ttf', 'dejavu/DejaVuSans*.ttf', 'liberation/LiberationSans*.ttf', 'freefont/FreeSans*.ttf', 'wqy/*.tt*']
    res = []
    for p in pats:
        for f in glob.glob('/usr/share/fonts/truetype/' + p.replace('[', '[[]')):
            if any(k in f for k in ('Italic', 'Oblique', 'Mono', 'Condensed')): continue
            res.append(f)
    for w in ('Regular', 'Medium', 'DemiLight', 'Bold'):
        res.append(f'/usr/share/fonts/opentype/noto/NotoSansCJK-{w}.ttc')
    return [f for f in res if os.path.exists(f)]
FONTS = fonts()

def load_font(path, px):
    if path.endswith('.ttc'):
        f = ImageFont.truetype(path, px, index=rng.randrange(4) if 'Noto' in path else 0)
    else:
        f = ImageFont.truetype(path, px)
    try:
        ax = f.get_variation_axes(); v = []
        for a in ax:
            n = a['name'].decode() if isinstance(a['name'], bytes) else a['name']
            if 'eight' in n: v.append(rng.choice([350, 400, 450, 500, 600, 700]))
            elif 'idth' in n: v.append(rng.uniform(max(a['minimum'], 88), a['maximum']))
            else: v.append(a['default'])
        f.set_variation_by_axes([min(max(x, a['minimum']), a['maximum']) for x, a in zip(v, ax)])
    except Exception:
        pass
    return f

def scenery(h, w):
    img = np.zeros((h, w, 3), np.float32)
    base = nprng.uniform(20, 170, 3)
    for o in (3, 7, 17, 40):
        n = nprng.normal(0, 1, (max(2, h*o//200+2), max(2, w*o//200+2), 3)).astype(np.float32)
        img += cv2.resize(n, (w, h), interpolation=cv2.INTER_CUBIC) * rng.uniform(5, 45)
    img += base
    for _ in range(rng.randrange(0, 5)):
        c = [rng.uniform(40, 255)]*3 if rng.random() < .5 else list(nprng.uniform(30, 255, 3))
        cv2.line(img, (rng.randrange(w), rng.randrange(h)), (rng.randrange(w), rng.randrange(h)), c, rng.randrange(1, max(2, h//12)), cv2.LINE_AA)
    return np.clip(img, 0, 255)

def strip(text, font):
    H = rng.choice([720, 800, 900, 1080, 1080, 1080, 1440, 1440, 2160])
    S = 4  # draw large, then shrink: gives realistic sub-pixel edges
    pad = 0.012
    w, h = int((BOX[1]-BOX[0]+2*pad)*H), int((BOX[3]-BOX[2]+2*pad)*H)
    bg = scenery(h, w)
    a = rng.uniform(.35, .85); panel = np.array([rng.uniform(20, 50), rng.uniform(45, 75), rng.uniform(50, 85)], np.float32)
    bg = bg*(1-a) + panel*a
    f0 = load_font(font, 200); bb = f0.getbbox('0'); px = 200 * (DH*H*S*rng.uniform(.93, 1.08)) / (bb[3]-bb[1])
    f = load_font(font, max(8, int(px)))
    im = Image.new('L', (w*S, h*S)); d = ImageDraw.Draw(im)
    x = (0.021-BOX[0]+pad)*H*S + rng.uniform(-3, 3)*S; yc = h*S/2 + rng.uniform(-2, 2)*S
    adv = max(f.getlength(c) for c in '0123456789') * rng.uniform(.97, 1.06)
    zb = f.getbbox('0')
    for ch in text:
        if ch.isdigit():
            d.text((x + (adv-f.getlength(ch))/2, yc-(zb[1]+zb[3])/2), ch, fill=255, font=f); x += adv
        else:
            d.text((x, yc-(zb[1]+zb[3])/2), ch, fill=255, font=f); x += max(f.getlength(ch), adv*.33 if ch == "'" else adv*.6) + rng.uniform(0, .08)*adv
    m = np.asarray(im, np.float32)/255
    if rng.random() < .35:
        sh = rng.uniform(-.06, .06); wd = rng.uniform(.93, 1.06)
        M = np.float32([[wd, sh, (1-wd)*w*S*.4], [0, 1, 0]]); m = cv2.warpAffine(m, M, (w*S, h*S))
    m = cv2.resize(m, (w, h), interpolation=cv2.INTER_AREA)
    halo = cv2.GaussianBlur(m, (0, 0), max(.6, H/900))
    out = bg*(1-np.clip(halo*rng.uniform(.6, 1.6), 0, .9)[..., None])
    col = np.array([rng.uniform(205, 255)]*3, np.float32) - nprng.uniform(0, 25, 3).astype(np.float32)
    al = (m*rng.uniform(.82, 1))[..., None]
    out = out*(1-al) + col*al
    if rng.random() < .5: out = cv2.GaussianBlur(out, (0, 0), rng.uniform(.3, .75)*H/1080)
    out = np.clip(out + nprng.normal(0, rng.uniform(0, 5), out.shape), 0, 255).astype(np.uint8)
    q = rng.choice([28, 40, 55, 70, 85, 95]); out = cv2.imdecode(cv2.imencode('.jpg', out, [cv2.IMWRITE_JPEG_QUALITY, q])[1], 1)
    p = int(round(pad*H)) + rng.choice([-1, 0, 0, 1])
    cw, chh = int(round((BOX[1]-BOX[0])*H)), int(round((BOX[3]-BOX[2])*H))
    return cv2.resize(out[p:p+chh, p:p+cw], (SW, SH), interpolation=cv2.INTER_CUBIC)

def make(n, pool):
    d = tempfile.mkdtemp(); labels = []
    for i in range(n):
        t = '%02d\'%02d"%02d' % (rng.randrange(60), rng.randrange(60), rng.randrange(100))
        cv2.imwrite(f'{d}/{i:06d}.png', strip(t, rng.choice(pool)), [cv2.IMWRITE_PNG_COMPRESSION, 1]); labels.append([int(c) for c in t if c.isdigit()])
    subprocess.check_call([TOOL, 'extract', d, d+'.bin'])
    raw = open(d+'.bin', 'rb').read(); o = 0; X = []; Y = []; good = 0
    for l in labels:
        k, = struct.unpack_from('<I', raw, o); o += 4
        p = np.frombuffer(raw, '<f4', k*384, o).reshape(k, 384); o += k*384*4
        if k == 6: X.append(p); Y += l; good += 1
    return np.vstack(X), np.array(Y), good/n, d

def family(f):
    b = os.path.basename(f).split('-')[0].split('[')[0]
    return 'wqy' if 'wqy' in f else b

def augment(X, k):
    """Extra copies with small shifts, blur, stroke weight and noise changes."""
    out = [X]
    for _ in range(k):
        Z = X.reshape(-1, 24, 16).copy()
        dx, dy = nprng.integers(-1, 2, len(Z)), nprng.integers(-1, 2, len(Z))
        for sx in (-1, 0, 1):
            for sy in (-1, 0, 1):
                m = (dx == sx) & (dy == sy)
                if m.any() and (sx or sy): Z[m] = np.roll(np.roll(Z[m], sx, 2), sy, 1)
        g = nprng.uniform(.6, 1.7, (len(Z), 1, 1)).astype(np.float32); Z = np.power(Z, g)
        b = nprng.random(len(Z)) < .35
        Z[b] = (Z[b] + np.roll(Z[b], 1, 2) + np.roll(Z[b], -1, 2) + np.roll(Z[b], 1, 1) + np.roll(Z[b], -1, 1)) / 4.2
        Z *= nprng.uniform(.8, 1.12, (len(Z), 1, 1)).astype(np.float32)
        Z += nprng.normal(0, .035, Z.shape).astype(np.float32) * (nprng.random((len(Z), 1, 1)) < .6)
        out.append(np.clip(Z, 0, 1).reshape(-1, 384))
    return np.vstack(out)

def fit(X, Y):
    from sklearn.neural_network import MLPClassifier
    clf = MLPClassifier((80, 40), alpha=.02, batch_size=256, learning_rate_init=1.2e-3, max_iter=14, random_state=1)
    clf.fit(augment(X, 2), np.tile(Y, 3)); return clf

if __name__ == '__main__':
    import warnings; warnings.filterwarnings('ignore')
    fams = sorted({family(f) for f in FONTS}); per = max(150, N // len(fams)); data = {}
    for fam in fams:
        X, Y, g, _ = make(per, [f for f in FONTS if family(f) == fam]); data[fam] = (X, Y)
        print('%-18s isolated %.2f  digits %d' % (fam, g, len(Y)), flush=True)
    acc = []
    for i in range(3):  # leave whole typefaces out to see how well it generalises
        out = fams[i::3]
        c = fit(np.vstack([data[f][0] for f in fams if f not in out]), np.concatenate([data[f][1] for f in fams if f not in out]))
        for f in out:
            acc.append(c.score(*data[f])); print('unseen %-18s %.4f' % (f, acc[-1]), flush=True)
    print('mean accuracy on unseen typefaces %.4f' % np.mean(acc))
    X, Y = np.vstack([d[0] for d in data.values()]), np.concatenate([d[1] for d in data.values()])
    clf = fit(X, Y); print('final network on its own data %.4f' % clf.score(X, Y))
    with open(OUT, 'wb') as f:
        f.write(struct.pack('<I', len(clf.coefs_)))
        for W, b in zip(clf.coefs_, clf.intercepts_):
            f.write(struct.pack('<II', W.shape[0], W.shape[1])); f.write(W.T.astype('<f4').tobytes()); f.write(b.astype('<f4').tobytes())
    print('wrote', OUT, os.path.getsize(OUT), 'bytes')
