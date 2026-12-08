"""Makes the share-card fonts (go/sharecard/themes/<app>/fonts) from the fonts that each app already ships.

The card renderer reads only TrueType, at one weight in each file. This script takes the files of each app
(WOFF2 and variable TTF). It pins the weights and optical sizes that the card uses. It adds the stylistic sets that
the app turns on in CSS (Half-Life: Inter cv11 and ss01). It keeps Latin and writes one TTF for each role.
Each derived font gets a new family name, because the SIL OFL does not let a modified font use a Reserved Font Name.
The licence of each family goes next to it.

It needs fontTools and brotli (a temporary venv is sufficient):
    python3 -m venv /tmp/fv && /tmp/fv/bin/pip install fonttools brotli
    /tmp/fv/bin/python design/scripts/card-fonts.py <folder holding the app repos> [app ...]
Run it again only when an app changes a face. The output is committed. Give app names to make only those fonts again.
"""
import io
import os
import sys

from fontTools.subset import Options, Subsetter
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, '..', '..', 'go', 'sharecard', 'themes')

# Latin, Latin-1, general punctuation (… · – — ’ “ ”), × and the euro and minus signs.
UNICODES = list(range(0x20, 0x7F)) + list(range(0xA0, 0x100)) + list(range(0x2010, 0x2028)) + \
    list(range(0x2030, 0x203B)) + [0x20AC, 0x2212, 0x00D7, 0x2192, 0x2190]

# app: (family prefix for the new names, [(role file, source, axes, features to add)], licences)
APPS = {
    'tare': ('Tare Card', [
        ('sans-400', 'fillproof/brand/fonts/ibm-plex-sans-latin-400-normal.woff2', {}, []),
        ('sans-500', 'fillproof/brand/fonts/ibm-plex-sans-latin-500-normal.woff2', {}, []),
        ('sans-600', 'fillproof/brand/fonts/ibm-plex-sans-latin-600-normal.woff2', {}, []),
        ('mono-500', 'fillproof/brand/fonts/ibm-plex-mono-latin-500-normal.woff2', {}, []),
    ], [('LICENSE-IBM-Plex.txt', 'fillproof/brand/fonts/LICENSE-IBM-Plex.txt')]),
    'halflife': ('Half-Life Card', [
        ('sans-400', 'half-life/web/static/fonts/inter-4.1-latin.woff2', {'wght': 400, 'opsz': 22}, ['cv11', 'ss01']),
        ('sans-500', 'half-life/web/static/fonts/inter-4.1-latin.woff2', {'wght': 500, 'opsz': 22}, ['cv11', 'ss01']),
        ('sans-600', 'half-life/web/static/fonts/inter-4.1-latin.woff2', {'wght': 600, 'opsz': 32}, ['cv11', 'ss01']),
        ('mono-500', 'half-life/web/static/fonts/jetbrains-mono-2.304-latin.woff2', {'wght': 500}, []),
        ('brand-600', 'half-life/web/static/fonts/SourceSerif4-var.ttf', {'wght': 600, 'opsz': 30}, []),
        ('headline-500', 'half-life/web/static/fonts/SourceSerif4-var.ttf', {'wght': 500, 'opsz': 42}, []),
    ], [('OFL-SourceSerif4.txt', 'half-life/web/static/fonts/OFL-SourceSerif4.txt'),
        ('OFL-Inter.txt', 'gen:half-life/web/static/fonts/inter-4.1-latin.woff2'),
        ('OFL-JetBrainsMono.txt', 'gen:half-life/web/static/fonts/jetbrains-mono-2.304-latin.woff2')]),
    'mandate': ('Mandate Card', [
        ('sans-400', 'mandate/web/static/fonts/SchibstedGrotesk-var.woff2', {'wght': 400}, []),
        ('sans-500', 'mandate/web/static/fonts/SchibstedGrotesk-var.woff2', {'wght': 500}, []),
        ('sans-600', 'mandate/web/static/fonts/SchibstedGrotesk-var.woff2', {'wght': 600}, []),
        ('mono-500', 'mandate/web/static/fonts/AzeretMono-var.woff2', {'wght': 500}, []),
        ('brand-650', 'mandate/web/static/fonts/SchibstedGrotesk-var.woff2', {'wght': 650}, []),
        ('headline-550', 'mandate/web/static/fonts/Literata-var.woff2', {'wght': 550, 'opsz': 36}, []),
    ], [('OFL-SchibstedGrotesk.txt', 'mandate/web/static/fonts/OFL-SchibstedGrotesk.txt'),
        ('OFL-Literata.txt', 'mandate/web/static/fonts/OFL-Literata.txt'),
        ('OFL-AzeretMono.txt', 'mandate/web/static/fonts/OFL-AzeretMono.txt')]),
    # The Statement card of Reckoner sets its sentence at 54 px. At that size, the browser uses the display optical
    # size of Source Serif. The other faces are the faces of Half-Life.
    'reckoner': ('Reckoner Card', [
        ('display-500', 'half-life/web/static/fonts/SourceSerif4-var.ttf', {'wght': 500, 'opsz': 54}, []),
        ('display-600', 'half-life/web/static/fonts/SourceSerif4-var.ttf', {'wght': 600, 'opsz': 54}, []),
    ], [('OFL-SourceSerif4.txt', 'half-life/web/static/fonts/OFL-SourceSerif4.txt')]),
}


def bake(font, features):
    """Points the cmap at the glyphs that a single-substitution feature selects, so the face draws them by default."""
    if not features or 'GSUB' not in font:
        return
    gsub = font['GSUB'].table
    lookups = set()
    for rec in gsub.FeatureList.FeatureRecord:
        if rec.FeatureTag in features:
            lookups.update(rec.Feature.LookupListIndex)
    swap = {}
    for i in sorted(lookups):
        lk = gsub.LookupList.Lookup[i]
        for st in lk.SubTable:
            if lk.LookupType == 7:
                st = st.ExtSubTable
            if getattr(st, 'mapping', None):
                swap.update(st.mapping)
    for table in font['cmap'].tables:
        if table.isUnicode():
            table.cmap = {u: swap.get(g, g) for u, g in table.cmap.items()}


def rename(font, family, style):
    name = font['name']
    full = f'{family} {style}'
    ps = full.replace(' ', '')
    for rec in list(name.names):
        if rec.nameID in (1, 2, 3, 4, 6, 16, 17, 21, 22, 25):
            name.removeNames(nameID=rec.nameID)
    for nid, val in ((1, full), (2, 'Regular'), (3, f'{ps};longtail-sharecard'), (4, full), (6, ps)):
        name.setName(val, nid, 3, 1, 0x409)
        name.setName(val, nid, 1, 0, 0)
    for tag in ('STAT',):
        if tag in font:
            del font[tag]


def make(src, axes, features, family, role):
    font = TTFont(src)
    if 'fvar' in font:
        pins = {a.axisTag: axes.get(a.axisTag, a.defaultValue) for a in font['fvar'].axes}
        font = instantiateVariableFont(font, pins, updateFontNames=False)
    bake(font, features)
    opts = Options()
    opts.layout_features = ['kern', 'liga', 'calt', 'ccmp', 'locl', 'mark', 'mkmk']
    opts.name_IDs = ['*']
    opts.name_languages = ['*']
    opts.notdef_outline = True
    opts.hinting = False
    sub = Subsetter(opts)
    sub.populate(unicodes=UNICODES)
    sub.subset(font)
    rename(font, family, role.replace('-', ' ').title())
    font.flavor = None
    buf = io.BytesIO()
    font.save(buf)
    return buf.getvalue(), TTFont(src)['name'].getDebugName(0)


def ofl(copyright_line, body_src):
    body = open(body_src, encoding='utf-8').read()
    return copyright_line.strip() + '\n\n' + body[body.index('This Font Software is licensed'):]


def main(root, only):
    body_src = os.path.join(root, 'half-life/web/static/fonts/OFL-SourceSerif4.txt')
    for app, (family, roles, licences) in APPS.items():
        if only and app not in only:
            continue
        out = os.path.join(OUT, app, 'fonts')
        os.makedirs(out, exist_ok=True)
        for f in os.listdir(out):
            os.remove(os.path.join(out, f))
        for role, src, axes, feats in roles:
            data, _ = make(os.path.join(root, src), axes, feats, family, role)
            open(os.path.join(out, role + '.ttf'), 'wb').write(data)
            print(f'{app}/{role}.ttf {len(data) // 1024} KB')
        for dst, src in licences:
            if src.startswith('gen:'):
                cp = TTFont(os.path.join(root, src[4:]))['name'].getDebugName(0)
                text = ofl(cp, body_src)
            else:
                text = open(os.path.join(root, src), encoding='utf-8').read()
            open(os.path.join(out, dst), 'w', encoding='utf-8').write(text)
        open(os.path.join(out, 'NOTICE.txt'), 'w', encoding='utf-8').write(
            f'The fonts in this folder are modified versions (one weight each, Latin only, renamed "{family} ...")\n'
            'of the faces the app ships, made by design/scripts/card-fonts.py. Each is under the licence file\n'
            'beside it (SIL Open Font License 1.1), not under the platform\'s Apache-2.0 licence.\n')


if __name__ == '__main__':
    if len(sys.argv) < 2 or any(a not in APPS for a in sys.argv[2:]):
        sys.exit('usage: card-fonts.py <folder holding fillproof, half-life and mandate> [' + ' | '.join(APPS) + ' ...]')
    main(os.path.abspath(sys.argv[1]), sys.argv[2:])
