# -*- coding: utf-8 -*-
"""生成应用图标 app.ico：朱红圆角印章 + 楷体「诗」字，多尺寸。"""
import os
import sys

from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "server", "web", "app.ico")
FONTS = [r"C:\Windows\Fonts\SIMKAI.TTF", r"C:\Windows\Fonts\STKAITI.TTF", r"C:\Windows\Fonts\simsun.ttc"]

RED = (156, 42, 34, 255)
RED_DARK = (120, 28, 22, 255)
PAPER = (250, 244, 228, 255)


def pick_font(size):
    for f in FONTS:
        if os.path.exists(f):
            try:
                return ImageFont.truetype(f, size)
            except Exception:
                continue
    return ImageFont.load_default()


def draw_icon(size):
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    pad = max(1, int(size * 0.06))
    r = int(size * 0.18)
    # 圆角红底
    d.rounded_rectangle([pad, pad, size - pad - 1, size - pad - 1], radius=r, fill=RED)
    # 内描边，仿印章边框
    m = pad + max(1, int(size * 0.08))
    d.rounded_rectangle([m, m, size - m - 1, size - m - 1], radius=max(1, int(r * 0.6)),
                        outline=PAPER, width=max(1, int(size * 0.03)))
    # 字
    ch = "诗"
    fs = int(size * 0.62)
    font = pick_font(fs)
    box = d.textbbox((0, 0), ch, font=font)
    tw, th = box[2] - box[0], box[3] - box[1]
    d.text(((size - tw) / 2 - box[0], (size - th) / 2 - box[1]), ch, font=font, fill=PAPER)
    return img


def main():
    sizes = [16, 24, 32, 48, 64, 128, 256]
    big = draw_icon(256)
    os.makedirs(os.path.dirname(os.path.abspath(OUT)), exist_ok=True)
    big.save(OUT, format="ICO", sizes=[(s, s) for s in sizes])
    # 顺带保存一张 PNG 预览，便于检查
    prev = os.path.join(HERE, "..", ".tmp", "app-icon-preview.png")
    os.makedirs(os.path.dirname(os.path.abspath(prev)), exist_ok=True)
    big.save(prev)
    print("icon written:", os.path.abspath(OUT), os.path.getsize(OUT), "bytes")


if __name__ == "__main__":
    sys.exit(main() or 0)
