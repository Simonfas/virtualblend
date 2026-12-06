package main

import (
	"encoding/json"
	"testing"
)

func TestSelectedAppRouting(t *testing.T) {
	opts := map[string]AppOption{"discord.exe": {Included: true, Volume: 150}, "spotify.exe": {Volume: 100}}
	d := transform(frame{.2, .2}, appChannel(modeSelected, appOption(opts, "discord.exe")))
	s := transform(frame{.5, .5}, appChannel(modeSelected, appOption(opts, "spotify.exe")))
	if abs(d.L-.3) > 0.00001 || s != (frame{}) {
		t.Fatalf("discord %v, spotify %v", d, s)
	}
}
func TestAllAppMix(t *testing.T) {
	a := []frame{transform(frame{.4, .4}, appChannel(modeAllApps, AppOption{Volume: 50}))}
	b := []frame{transform(frame{.1, .2}, appChannel(modeAllApps, AppOption{Volume: 200}))}
	mixAdd(a, b)
	if abs(a[0].L-.4) > 0.00001 || abs(a[0].R-.6) > 0.00001 {
		t.Fatal(a)
	}
	if transform(frame{1, 1}, appChannel(modeAllApps, AppOption{Mute: true, Volume: 100})) != (frame{}) {
		t.Fatal("mute failed")
	}
	if appOption(nil, "new.exe").Volume != 100 {
		t.Fatal("default volume")
	}
}
func TestAppConfigRoundTrip(t *testing.T) {
	c := defaults()
	c.Mode = modeSelected
	c.Apps["discord.exe"] = AppOption{true, 75, false}
	b, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	var d Config
	if e = json.Unmarshal(b, &d); e != nil {
		t.Fatal(e)
	}
	if d.Mode != c.Mode || d.Apps["discord.exe"] != c.Apps["discord.exe"] {
		t.Fatal(d)
	}
}
