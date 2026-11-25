package resample

// Stereo16 nearest-neighbour resample of interleaved s16le stereo.
func Stereo16(src []byte, from, to int) []byte {
	if from <= 0 || to <= 0 || len(src) < 4 {
		return src
	}
	if from == to {
		return src
	}
	inFrames := len(src) / 4
	outFrames := inFrames * to / from
	if outFrames < 1 {
		outFrames = 1
	}
	out := make([]byte, outFrames*4)
	for i := 0; i < outFrames; i++ {
		srcI := i * from / to
		if srcI >= inFrames {
			srcI = inFrames - 1
		}
		copy(out[i*4:i*4+4], src[srcI*4:srcI*4+4])
	}
	return out
}
