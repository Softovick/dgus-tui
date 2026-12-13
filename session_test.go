package main

import (
	"testing"
	"time"

	"github.com/softovick/dwin-go/dwin"
)

func TestFakePanelSeedsLiveInfo(t *testing.T) {
	f := newFakePanel(480, 320)
	d := dwin.New(f)
	d.Timeout = time.Second
	info, err := readLiveInfo(d, "fake")
	if err != nil {
		t.Fatal(err)
	}
	if info.width != 480 || info.height != 320 {
		t.Fatalf("resolution = %dx%d", info.width, info.height)
	}
	if info.ctp != 0x46 || info.gui != 0x65 || info.os != 0x22 {
		t.Fatalf("version = %02X/%02X/%02X", info.ctp, info.gui, info.os)
	}
	if !isFakePort("FAKE") || isFakePort("COM3") {
		t.Fatal("fake port detection")
	}
}
