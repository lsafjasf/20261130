import math
import struct
import tempfile
import unittest
from pathlib import Path

from latency_comp import (
    ImpulseResponse,
    ImpulseResponseError,
    detect_onset,
    load_impulse_response,
    measure_latency,
)


class ImpulseTests(unittest.TestCase):
    def test_threshold_detects_negative_onset(self):
        samples = (0.0, 0.001, -0.5, 0.2, 1.0)
        self.assertEqual(detect_onset(samples, threshold=0.05), 2)

    def test_silent_ir_is_rejected(self):
        with self.assertRaises(ImpulseResponseError):
            detect_onset((0.0, 0.0, 0.0))

    def test_ir_sample_rate_is_converted_to_project_rate(self):
        ir = ImpulseResponse.from_samples([0] * 8 + [1.0], sample_rate=96_000)
        self.assertEqual(measure_latency(ir, 48_000), 4)

    def test_loads_pcm16_wav_as_mono(self):
        frames = [0, 1000, -1000, 32767, 0]
        payload = b"".join(struct.pack("<hh", value, value) for value in frames)
        fmt = struct.pack("<HHIIHH", 1, 2, 48_000, 192_000, 4, 16)
        chunks = (
            b"WAVE"
            + b"fmt " + struct.pack("<I", len(fmt)) + fmt
            + b"data" + struct.pack("<I", len(payload)) + payload
        )
        wav = b"RIFF" + struct.pack("<I", len(chunks)) + chunks
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "ir.wav"
            path.write_bytes(wav)
            ir = load_impulse_response(path)
        self.assertEqual(ir.sample_rate, 48_000)
        self.assertEqual(len(ir.samples), len(frames))
        self.assertTrue(math.isclose(ir.samples[3], 32767 / 32768))


if __name__ == "__main__":
    unittest.main()

