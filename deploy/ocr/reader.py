"""Internal reader. All PDFium and Paddle calls run on the same thread."""

import io
import re
from html.parser import HTMLParser

import numpy as np
from PIL import Image, ImageOps
import pypdfium2 as pdfium

MAX_PAGES = 60
MAX_TEXT = 600_000
MAX_PIXELS = 24_000_000


def build_model():
    from paddleocr import PPStructureV3
    return PPStructureV3(
        device="cpu", cpu_threads=4, enable_mkldnn=False,
        layout_detection_model_name="PP-DocLayout-M",
        text_detection_model_name="PP-OCRv5_mobile_det",
        text_recognition_model_name="latin_PP-OCRv5_mobile_rec",
        use_doc_orientation_classify=True, use_doc_unwarping=False,
        use_textline_orientation=False, use_table_recognition=True,
        use_formula_recognition=False, use_chart_recognition=False,
        use_seal_recognition=False, use_region_detection=False,
    )


class Table(HTMLParser):
    def __init__(self):
        super().__init__()
        self.lines = []
        self.row = []
        self.cell = []

    def handle_starttag(self, tag, attrs):
        if tag in ("td", "th"):
            self.cell = []
        if tag == "tr":
            self.row = []

    def handle_data(self, data):
        self.cell.append(data)

    def handle_endtag(self, tag):
        if tag in ("td", "th"):
            self.row.append(" ".join(self.cell).strip())
        if tag == "tr" and any(self.row):
            self.lines.append(" | ".join(self.row))


def text_of(result):
    raw = result["overall_ocr_res"]
    scores = raw["rec_scores"]
    lines = []
    tables = 0
    for block in result["parsing_res_list"]:
        content = block.content or ""
        if block.label == "table":
            html = Table()
            html.feed(content)
            if html.lines:
                tables += 1
                lines.extend(html.lines)
                continue
        if content.strip():
            lines.append(content.strip())
    # Layout detection can miss small captions or whole blocks.
    normalize = lambda s: re.sub(r"\W", "", s.casefold())
    seen = normalize(" ".join(lines))
    missing = [s for s in raw["rec_texts"] if normalize(s) not in seen]
    if not lines:
        lines = raw["rec_texts"]
    else:
        lines.extend(missing)
    score = round(100 * sum(float(v) for v in scores) / len(scores)) if len(scores) else 0
    return dict(text="\n".join(lines), tables=tables, ocr=True, score=score,
                check=bool(missing) or score < 90 or any(v < .75 for v in scores))


def recognize(image, model):
    image.thumbnail((2200, 2200))
    if "A" in image.getbands() or "transparency" in image.info:
        rgb = Image.new("RGB", image.size, "white")
        image = image.convert("RGBA")
        rgb.paste(image, mask=image.getchannel("A"))
        image = rgb
    pixels = np.asarray(image.convert("RGB"))[:, :, ::-1].copy()
    return text_of(next(iter(model.predict(pixels))))


def pdf_page(page, model):
    width, height = page.get_size()
    if not (1 <= width <= 15000 and 1 <= height <= 15000):
        raise ValueError("size")
    txt = page.get_textpage()
    try:
        if txt.count_chars() > MAX_TEXT:
            raise ValueError("size")
        text = txt.get_text_bounded().strip()
    finally:
        txt.close()
    # Do not mistake a selectable header or a page number for the scan's body.
    has_image = large_image = False
    for obj in page.get_objects(filter=[pdfium.raw.FPDF_PAGEOBJ_IMAGE]):
        has_image = True
        x0, y0, x1, y1 = obj.get_bounds()
        if abs((x1-x0)*(y1-y0)) > width * height * .32:
            large_image = True
            break
    if not text and not has_image and not any(page.get_objects()):
        return dict(text="", ocr=False, tables=0, check=True)
    if text and "\ufffd" not in text and (not large_image or len(text.strip()) >= 300):
        return dict(text=text, ocr=False, tables=0, check=large_image)
    scale = min(2.5, 2200 / max(width, height))
    bitmap = page.render(scale=scale)
    try:
        output = recognize(bitmap.to_pil(), model)
    finally:
        bitmap.close()
    if not output["text"].strip() and text:
        return dict(text=text, ocr=False, tables=0, check=True)
    return output


def pages(data, model):
    if data.startswith(b"%PDF-"):
        doc = pdfium.PdfDocument(data)
        try:
            if not 1 <= len(doc) <= MAX_PAGES:
                raise ValueError("size")
            yield len(doc)
            for i in range(len(doc)):
                page = doc[i]
                try:
                    output = pdf_page(page, model)
                finally:
                    page.close()
                yield output
        finally:
            doc.close()
    else:
        yield 1
        with Image.open(io.BytesIO(data), formats=["JPEG", "PNG"]) as img:
            if img.width * img.height > MAX_PIXELS or getattr(img, "n_frames", 1) != 1:
                raise ValueError("size")
            yield recognize(ImageOps.exif_transpose(img), model)
