package audit

// pad6 renders a frame number as a six-digit zero-padded string.
func pad6(n int) string {
	s := ""
	for v := n; v > 0; v /= 10 {
		s = string(rune('0'+v%10)) + s
	}
	for len(s) < 6 {
		s = "0" + s
	}
	return s
}

func maskFileName(frame int) string {
	return "occlusion." + pad6(frame) + ".png"
}
