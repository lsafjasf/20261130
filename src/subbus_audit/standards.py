"""Reference 5.1 -> stereo fold-down standards (ITU-R BS.775 style)."""

from .models import FoldLeg

MINUS_3DB = 0.7071

# A coefficient this far below full scale is treated as "not routed".
SILENT = 1e-4  # -80 dB

# Warn/error tolerances for gain comparisons, in dB.
GAIN_WARN_DB = 1.0
GAIN_ERROR_DB = 3.0

# Phase tolerance in degrees before a leg is flagged off-standard.
PHASE_WARN_DEG = 15.0


def loro_matrix():
    """LoRo: front at unity, C and surrounds fold at -3 dB, in phase."""
    return {
        "L": FoldLeg(gain_l=1.0),
        "R": FoldLeg(gain_r=1.0),
        "C": FoldLeg(gain_l=MINUS_3DB, gain_r=MINUS_3DB),
        "LFE": FoldLeg(),
        "Ls": FoldLeg(gain_l=MINUS_3DB),
        "Rs": FoldLeg(gain_r=MINUS_3DB),
    }


def ltrt_matrix():
    """LtRt: C at -3 dB; surrounds at -3 dB with +/-90 deg relative phase."""
    return {
        "L": FoldLeg(gain_l=1.0),
        "R": FoldLeg(gain_r=1.0),
        "C": FoldLeg(gain_l=MINUS_3DB, gain_r=MINUS_3DB),
        "LFE": FoldLeg(),
        "Ls": FoldLeg(gain_l=MINUS_3DB, phase_l_deg=90.0),
        "Rs": FoldLeg(gain_r=MINUS_3DB, phase_r_deg=-90.0),
    }


def reference_matrix(standard):
    if standard == "ltrt":
        return ltrt_matrix()
    return loro_matrix()


def wrap_phase(deg):
    """Wrap a phase angle to (-180, 180]."""
    wrapped = (deg + 180.0) % 360.0 - 180.0
    return wrapped if wrapped > -180.0 else 180.0
