package main

// Application capture modes: 0 preserves the original whole-device capture.
const (
	modeDesktop = iota
	modeSelected
	modeAllApps
)

type AppOption struct {
	Included bool
	Volume   int
	Mute     bool
}
type AppTarget struct {
	PID  uint32
	Name string
}

func appOption(options map[string]AppOption, name string) AppOption {
	if o, ok := options[name]; ok {
		o.Volume = max(0, min(200, o.Volume))
		return o
	}
	return AppOption{Volume: 100}
}
func appChannel(mode int, o AppOption) Channel {
	return Channel{Enabled: mode == modeAllApps || (mode == modeSelected && o.Included), Mute: o.Mute, Volume: o.Volume}
}
func mixAdd(dst, src []frame) {
	for i := range dst {
		dst[i].L += src[i].L
		dst[i].R += src[i].R
	}
}
