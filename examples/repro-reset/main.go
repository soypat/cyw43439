//go:build tinygo && (rp2040 || rp2350)

// repro-reset calls Reset and then Init again, over and over, with some bus
// traffic in between, and prints PASS/FAIL for each round over USB serial.
// It needs no network.
//
//	tinygo flash -target=pico -monitor ./examples/repro-reset
//
// (-target=pico2 for a Pico 2 W). On main every Init after a Reset fails, on
// both a Pico W and a Pico 2 W:
//
//	FAIL round 1 Init after Reset: failed to init bus
//	...
//	SUMMARY pass 0 fail 20 of 20
//
// With the pins held low while the chip is off (#90):
//
//	PASS round 1 1487 ms
//	...
//	SUMMARY pass 20 fail 0 of 20
package main

import (
	"time"

	"github.com/soypat/cyw43439"
)

const rounds = 20

func main() {
	time.Sleep(2 * time.Second) // Time to open the serial port.
	println("repro-reset: Init after Reset,", rounds, "rounds")
	dev := cyw43439.NewPicoWDevice()
	cfg := cyw43439.DefaultWifiConfig()
	if err := dev.Init(cfg); err != nil {
		println("FAIL first Init:", err.Error())
	} else {
		println("first Init ok")
	}
	pass, fail := 0, 0
	for i := 1; i <= rounds; i++ {
		traffic(dev)
		dev.Reset()
		t0 := time.Now()
		err := dev.Init(cfg)
		ms := time.Since(t0).Milliseconds()
		if err != nil {
			fail++
			println("FAIL round", i, "Init after Reset:", err.Error(), ms, "ms")
			continue
		}
		if _, err := dev.HardwareAddr6(); err != nil {
			fail++
			println("FAIL round", i, "Init ok but the chip doesn't answer:", err.Error())
			continue
		}
		pass++
		println("PASS round", i, ms, "ms")
	}
	for {
		println("SUMMARY pass", pass, "fail", fail, "of", rounds)
		time.Sleep(3 * time.Second)
	}
}

// traffic uses the bus before the reset: the LED, the MAC address, polling.
func traffic(dev *cyw43439.Device) {
	for j := 0; j < 6; j++ {
		dev.GPIOSet(0, j%2 == 0)
		time.Sleep(20 * time.Millisecond)
	}
	dev.HardwareAddr6()
	for j := 0; j < 50; j++ {
		dev.PollOne()
	}
}
