//go:build tinygo && (rp2040 || rp2350)

// repro-irq reads back the interrupt setup that Init leaves on the CYW43439:
//
//   - SPI_INTERRUPT_ENABLE_REGISTER (gSPI function 0, 0x0006).
//   - The SDIO core's host interrupt mask, SDIO_INT_HOST_MASK (0x18002024).
//
// Init writes both. Before the fix initBus wrote the enable set to
// SPI_INTERRUPT_REGISTER (0x0004, the status register, where a 1 only clears a bit),
// so the enable register only got F2_PACKET_AVAILABLE from Init. The host mask was
// written to SDIO_BASE_ADDRESS+SDIO_INT_HOST_MASK, but SDIO_INT_HOST_MASK already
// includes SDIO_BASE_ADDRESS, so the real mask register was never written.
//
// The program prints PASS/FAIL lines over USB serial and repeats them every
// few seconds. It runs unchanged before and after the fix:
//
//	tinygo flash -target=pico -monitor ./examples/repro-irq
//
// (-target=pico2 for a Pico 2 W). Expected output on main, then with the fix:
//
//	FAIL SPI_INTERRUPT_ENABLE_REGISTER (0x0006) got 0x00000020 want 0x000000be
//	FAIL SDIO_INT_HOST_MASK            (0x18002024) got 0x20000000 want 0x00000020
//
//	PASS SPI_INTERRUPT_ENABLE_REGISTER (0x0006) got 0x000000be want 0x000000be
//	PASS SDIO_INT_HOST_MASK            (0x18002024) got 0x00000020 want 0x00000020
//
// Unexported driver methods are reached with go:linkname (TinyGo symbol names).
package main

import (
	"time"
	_ "unsafe"

	"github.com/soypat/cyw43439"
	"github.com/soypat/cyw43439/whd"
)

//go:linkname read16 (*github.com/soypat/cyw43439.Device).read16
func read16(d *cyw43439.Device, fn uint32, addr uint32) (uint16, error)

//go:linkname bpRead32 (*github.com/soypat/cyw43439.Device).bp_read32
func bpRead32(d *cyw43439.Device, addr uint32) (uint32, error)

const (
	funcBus = 0 // cyw43439.FuncBus

	// withBluetooth selects DefaultWifiBluetoothConfig, where Init sets the host
	// mask to I_HMB_FC_CHANGE (Bluetooth flow control). With false it uses
	// DefaultWifiConfig and the expected mask is I_HMB_SW_MASK.
	withBluetooth = true

	// Interrupts enabled by Raspberry Pi's cyw43-driver (cyw43_ll.c) without F1_INTR,
	// which this driver does not use (Bluetooth is polled).
	wantIrqEnable = whd.F2_F3_FIFO_RD_UNDERFLOW | whd.F2_F3_FIFO_WR_OVERFLOW |
		whd.COMMAND_ERROR | whd.DATA_ERROR | whd.F2_PACKET_AVAILABLE | whd.F1_OVERFLOW

	// Address the host mask was written to before the fix (outside the core register space).
	wrongHostMaskAddr = whd.SDIO_BASE_ADDRESS + whd.SDIO_INT_HOST_MASK
	// Address bt_has_work read before the fix: the SDIO core's base, not its interrupt status.
	wrongIntStatusAddr = whd.SDIO_BASE_ADDRESS

	// readWrongAddr also reads the address the host mask went to before the fix.
	// Off by default: nothing is mapped there and a backplane read of an unmapped
	// address may not return.
	readWrongAddr = false
)

func main() {
	time.Sleep(2 * time.Second) // Time to open the serial port.
	println("repro-irq: interrupt registers after Init")
	dev := cyw43439.NewPicoWDevice()
	cfg := cyw43439.DefaultWifiConfig()
	wantHostMask := uint32(whd.I_HMB_SW_MASK)
	if withBluetooth {
		cfg = cyw43439.DefaultWifiBluetoothConfig()
		wantHostMask = whd.I_HMB_FC_CHANGE // Init writes it after I_HMB_SW_MASK, replacing it.
	}
	err := dev.Init(cfg)
	if err != nil {
		println("Init failed:", err.Error())
	}

	irqEnable, err1 := read16(dev, funcBus, whd.SPI_INTERRUPT_ENABLE_REGISTER)
	hostMask, err2 := bpRead32(dev, whd.SDIO_INT_HOST_MASK)
	intStatus, err3 := bpRead32(dev, whd.SDIO_INT_STATUS)
	sdioBase, err4 := bpRead32(dev, wrongIntStatusAddr)
	var wrongVal uint32
	var err5 error
	if readWrongAddr {
		wrongVal, err5 = bpRead32(dev, wrongHostMaskAddr)
	}
	for {
		println()
		println("bluetooth mode:", withBluetooth)
		report("SPI_INTERRUPT_ENABLE_REGISTER (0x0006)", uint32(irqEnable), wantIrqEnable, err1)
		report("SDIO_INT_HOST_MASK            ("+hex32(whd.SDIO_INT_HOST_MASK)+")", hostMask, wantHostMask, err2)
		println("INFO host mask before the fix went to", hex32(wrongHostMaskAddr), "= SDIO_BASE_ADDRESS+SDIO_INT_HOST_MASK")
		if readWrongAddr {
			println("INFO read", hex32(wrongHostMaskAddr), "=", hex32(wrongVal), errstr(err5))
		}
		println("INFO SDIO_INT_STATUS", hex32(whd.SDIO_INT_STATUS), "=", hex32(intStatus), errstr(err3), "(what bt_has_work reads after the fix)")
		println("INFO SDIO_BASE_ADDRESS", hex32(wrongIntStatusAddr), "=", hex32(sdioBase), errstr(err4), "(what bt_has_work read before the fix)")
		time.Sleep(5 * time.Second)
	}
}

func report(name string, got, want uint32, err error) {
	if err == nil && got == want {
		print("PASS ")
	} else {
		print("FAIL ")
	}
	println(name, "got", hex32(got), "want", hex32(want), errstr(err))
}

func errstr(err error) string {
	if err != nil {
		return "err=" + err.Error()
	}
	return ""
}

func hex32(v uint32) string {
	const digits = "0123456789abcdef"
	var b [10]byte
	b[0], b[1] = '0', 'x'
	for i := 0; i < 8; i++ {
		b[9-i] = digits[v&0xf]
		v >>= 4
	}
	return string(b[:])
}
