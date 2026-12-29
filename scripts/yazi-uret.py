#!/usr/bin/env python3
"""LG ekranının harflerini üretir: internal/ekran/yazi.bin

Kullanım: yazi-uret.py IBMPlexMono-Medium.woff DejaVuSansMono.ttf internal/ekran/yazi.bin
Harfler IBM Plex Mono'dan, onda olmayan işaretler DejaVu Sans Mono'dan gelir.
Biçim: her harf için 4 bayt unicode numarası (küçük uçlu) + 8x16 nokta, her nokta 0..15.
"""
import struct
import sys
from PIL import Image, ImageDraw, ImageFont

W, H, BASE = 8, 16, 12
plex = ImageFont.truetype(sys.argv[1], 13.333)
yedek = ImageFont.truetype(sys.argv[2], 13)
isaret = "●○✓★♥→←↑↓"
harfler = (
    [chr(c) for c in range(0x21, 0x7F)]
    + [chr(c) for c in range(0xA1, 0x180) if c != 0xAD]
    + list("–—‘’“”•…›‹€₺")
    + list(isaret)
)


def ciz(font, h):
    im = Image.new("L", (W, H), 0)
    ImageDraw.Draw(im).text((0, BASE), h, fill=255, font=font, anchor="ls")
    return im


with open(sys.argv[3], "wb") as f:
    yok = ciz(plex, "\U000f1234").tobytes()
    for h in harfler:
        im = ciz(yedek if h in isaret else plex, h)
        if im.tobytes() == yok:
            im = ciz(yedek, h)
        f.write(struct.pack("<I", ord(h)) + bytes((p * 15 + 127) // 255 for p in im.tobytes()))
