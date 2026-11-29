const UINT16_RANGE = 0x1_0000;

export function toUint16(value: number): number {
  return value & 0xffff;
}

/**
 * Signed distance from `previous` to `current` in the 16-bit RTP sequence
 * space. A small negative result means reordering; a large negative result can
 * mean a stream reset.
 */
export function sequenceDistance(current: number, previous: number): number {
  return ((((current - previous) & 0xffff) + 0x8000) & 0xffff) - 0x8000;
}

export function nextSequence(sequence: number): number {
  return (sequence + 1) & 0xffff;
}

export function isUint16(value: number): boolean {
  return Number.isInteger(value) && value >= 0 && value < UINT16_RANGE;
}

export function isUint32(value: number): boolean {
  return Number.isInteger(value) && value >= 0 && value < 0x1_0000_0000;
}

/**
 * Shortest signed distance in the 32-bit RTP timestamp space.
 */
export function timestampDistance(current: number, previous: number): number {
  return (current - previous) | 0;
}
