"""Sandbox only (clip_recorder.py), never shipped: what happens in each film."""
import math

from clip_recorder import RECORDS, motor, tap_row

SCENES = {}


def scene(f):
    SCENES[f.__name__.replace("scene_", "")] = f
    return f
