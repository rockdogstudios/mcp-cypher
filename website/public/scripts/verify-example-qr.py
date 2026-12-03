#!/usr/bin/env python3
"""Optional local review: independently decode the QR from actual browser screenshots.

Requires existing ffmpeg and libzbar on the review host; not a build or runtime dependency.
No network, real invitation, key, or token is used.
"""
import ctypes as C
import ctypes.util
import json
from pathlib import Path
import struct
import subprocess
import sys

PAYLOAD = 'CYPHER EXAMPLE ONLY. NO LIVE INVITATION.'
root = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).resolve().parent.parent / 'evidence'
lib = C.CDLL(ctypes.util.find_library('zbar'))
P = C.c_void_p
for name, args, result in [
    ('zbar_image_scanner_create', [], P), ('zbar_image_scanner_destroy', [P], None),
    ('zbar_image_create', [], P), ('zbar_image_destroy', [P], None),
    ('zbar_image_set_format', [P, C.c_ulong], None),
    ('zbar_image_set_size', [P, C.c_uint, C.c_uint], None),
    ('zbar_image_set_data', [P, P, C.c_ulong, P], None),
    ('zbar_scan_image', [P, P], C.c_int), ('zbar_image_first_symbol', [P], P),
    ('zbar_symbol_get_data', [P], P), ('zbar_symbol_get_data_length', [P], C.c_uint),
]:
    fn = getattr(lib, name)
    fn.argtypes, fn.restype = args, result
results = []
for name in ('qr-1440.png', 'qr-390.png', 'qr-no-js-390.png'):
    path = root / name
    header = path.read_bytes()[:24]
    assert header[:8] == b'\x89PNG\r\n\x1a\n'
    w, h = struct.unpack('>II', header[16:24])
    raw = subprocess.check_output(['ffmpeg', '-v', 'error', '-i', str(path), '-f', 'rawvideo', '-pix_fmt', 'gray', '-'])
    assert len(raw) == w * h
    scanner, img = lib.zbar_image_scanner_create(), lib.zbar_image_create()
    buf = C.create_string_buffer(raw)
    try:
        lib.zbar_image_set_format(img, int.from_bytes(b'Y800', 'little'))
        lib.zbar_image_set_size(img, w, h)
        lib.zbar_image_set_data(img, C.cast(buf, P), len(raw), None)
        count = lib.zbar_scan_image(scanner, img)
        assert count == 1, (name, count)
        symbol = lib.zbar_image_first_symbol(img)
        decoded = C.string_at(lib.zbar_symbol_get_data(symbol), lib.zbar_symbol_get_data_length(symbol)).decode('utf-8')
        assert decoded == PAYLOAD, (name, decoded)
        results.append({'screenshot': name, 'width': w, 'height': h, 'decoded': decoded})
    finally:
        lib.zbar_image_destroy(img)
        lib.zbar_image_scanner_destroy(scanner)
receipt = {'decoder': 'libzbar, actual browser screenshots', 'payloadContainsNoUrlOrInvitation': True, 'results': results}
(root / 'qr-decode-check.json').write_text(json.dumps(receipt, indent=2) + '\n')
print(json.dumps(receipt, indent=2))
