from unittest import TestCase
from unittest.mock import patch
from types import SimpleNamespace
from time import monotonic

import service
from reader import pages, text_of


class ReaderTests(TestCase):
    def test_cells(self):
        html = "<table><tr><td>Portale</td><td>15,5%</td></tr></table>"
        result = text_of(dict(overall_ocr_res=dict(rec_texts=["Portale", "15,5%", "Note"],
                                                  rec_scores=[.99, .70, .97]),
                              parsing_res_list=[SimpleNamespace(label="table", content=html)]))
        self.assertEqual(result["tables"], 1)
        self.assertEqual(result["text"], "Portale | 15,5%\nNote")
        self.assertTrue(result["check"])

    def test_expire(self):
        with patch.dict(service.jobs, {"old": {"seen": monotonic()-650}, "recent": {"seen": monotonic()}}):
            service.expire()
            self.assertNotIn("old", service.jobs)
            self.assertIn("recent", service.jobs)

    def test_bad_image(self):
        with self.assertRaises(OSError):
            list(pages(b"not an image", None))

    def test_limit(self):
        with patch("reader.pdfium.PdfDocument") as pdf:
            pdf.return_value.__len__.return_value = 61
            with self.assertRaisesRegex(ValueError, "size"):
                list(pages(b"%PDF-1.6", None))
            pdf.return_value.close.assert_called_once()

    def test_jpeg_and_png(self):
        from io import BytesIO
        from PIL import Image
        for fmt in ("JPEG", "PNG"):
            data = BytesIO()
            Image.new("RGB", (50, 50)).save(data, format=fmt)
            with patch("reader.recognize", return_value={"text": "OK"}):
                self.assertEqual(list(pages(data.getvalue(), None)), [1, {"text": "OK"}])
